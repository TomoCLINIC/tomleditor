// Package preview runs the command that serves the site locally, and opens
// it in the browser.
package preview

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

// Server is a running preview command.
type Server struct {
	cmd  *exec.Cmd
	done chan struct{}

	mu     sync.Mutex
	err    error
	output bytes.Buffer
}

// Start runs command in dir. Its output is kept for Output.
func Start(dir string, command []string) (*Server, error) {
	if len(command) == 0 {
		return nil, errors.New("no command")
	}
	s := &Server{done: make(chan struct{})}
	s.cmd = exec.Command(command[0], command[1:]...)
	s.cmd.Dir = dir
	s.cmd.Stdout = (*lockedWriter)(s)
	s.cmd.Stderr = (*lockedWriter)(s)
	setProcessGroup(s.cmd)
	if err := s.cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		err := s.cmd.Wait()
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
		close(s.done)
	}()
	return s, nil
}

type lockedWriter Server

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	// Keep the last 64 KiB.
	if w.output.Len() > 64<<10 {
		b := w.output.Bytes()
		w.output = *bytes.NewBuffer(append([]byte(nil), b[len(b)-32<<10:]...))
	}
	return w.output.Write(p)
}

// Output returns what the command printed lately.
func (s *Server) Output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.output.String()
}

// Exited reports whether the command has stopped, and why.
func (s *Server) Exited() (bool, error) {
	select {
	case <-s.done:
		s.mu.Lock()
		defer s.mu.Unlock()
		return true, s.err
	default:
		return false, nil
	}
}

// Stop stops the command and the processes it started.
func (s *Server) Stop() {
	if exited, _ := s.Exited(); exited {
		return
	}
	killProcessGroup(s.cmd, false)
	select {
	case <-s.done:
		return
	case <-time.After(5 * time.Second):
	}
	// It ignored the request to stop.
	killProcessGroup(s.cmd, true)
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
	}
}

// WaitReady polls url until it answers, the command exits, or ctx is done.
func (s *Server) WaitReady(ctx context.Context, url string) error {
	client := &http.Client{Timeout: 2 * time.Second}
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		if resp, err := client.Do(req); err == nil {
			resp.Body.Close()
			return nil
		}
		if exited, err := s.Exited(); exited {
			if err == nil {
				err = errors.New("exited")
			}
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// OpenURL opens url in the default browser.
func OpenURL(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
