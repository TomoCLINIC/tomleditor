//go:build !windows

package preview

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestStartStop(t *testing.T) {
	s, err := Start(t.TempDir(), []string{"sh", "-c", "echo hello; sleep 30 & wait"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if exited, _ := s.Exited(); exited {
		t.Fatal("exited early")
	}
	if !strings.Contains(s.Output(), "hello") {
		t.Errorf("output = %q", s.Output())
	}
	s.Stop()
	if exited, _ := s.Exited(); !exited {
		t.Error("still running after Stop")
	}
}

func TestStopIgnoringTerm(t *testing.T) {
	s, err := Start(t.TempDir(), []string{"sh", "-c", "trap '' TERM; echo ready; sleep 30"})
	if err != nil {
		t.Fatal(err)
	}
	for !strings.Contains(s.Output(), "ready") {
		time.Sleep(50 * time.Millisecond)
	}
	s.Stop()
	if exited, _ := s.Exited(); !exited {
		t.Error("still running after Stop")
	}
}

func TestWaitReady(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go http.Serve(ln, http.NotFoundHandler())

	s, err := Start(t.TempDir(), []string{"sleep", "30"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.WaitReady(ctx, "http://"+ln.Addr().String()+"/"); err != nil {
		t.Fatal(err)
	}

	failing, err := Start(t.TempDir(), []string{"false"})
	if err != nil {
		t.Fatal(err)
	}
	if err := failing.WaitReady(ctx, "http://127.0.0.1:1/"); err == nil {
		t.Error("no error for a command that exits")
	}
}
