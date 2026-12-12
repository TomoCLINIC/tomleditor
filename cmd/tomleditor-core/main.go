// Command tomleditor-core reads and writes the TOML values described by a
// tomleditor configuration file, with JSON input and output. It is meant
// for testing and for user interfaces that are not written in Go.
//
//	tomleditor-core [-C dir] [-config file] schema
//	tomleditor-core [-C dir] [-config file] check
//	tomleditor-core [-C dir] [-config file] get <path>
//	tomleditor-core [-C dir] [-config file] set [-n] <path> < values.json
//
// schema prints the configuration. check validates the configuration and
// the current values of every file. get prints the values of one file. set
// reads values in the same form as get prints them, writes them to the
// file, and prints the difference; with -n, the file is not written.
//
// The output is JSON. The exit status is 1 when check or set finds
// problems, and 2 on other errors.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/aymanbagabas/go-udiff"

	"github.com/TomoCLINIC/tomleditor/internal/schema"
	"github.com/TomoCLINIC/tomleditor/internal/tomledit"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// errProblems means the command ran but found problems; they are already
// in the output.
var errProblems = errors.New("problems found")

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("tomleditor-core", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("C", ".", "repository `dir`ectory")
	config := fs.String("config", "", "configuration `file` (default <dir>/"+schema.ConfigFile+")")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: tomleditor-core [-C dir] [-config file] schema | check | get <path> | set [-n] <path>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return 2
	}
	cmdName, cmdArgs := fs.Arg(0), fs.Args()[1:]

	c := &cli{dir: *dir, stdin: stdin, stdout: stdout}
	name := *config
	if name == "" {
		name = filepath.Join(*dir, schema.ConfigFile)
	}
	var err error
	if c.cfg, err = schema.LoadFile(name); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	switch cmdName {
	case "schema":
		err = c.schema(cmdArgs)
	case "check":
		err = c.check(cmdArgs)
	case "get":
		err = c.get(cmdArgs)
	case "set":
		err = c.set(cmdArgs, stderr)
	default:
		fs.Usage()
		return 2
	}
	switch {
	case errors.Is(err, errProblems):
		return 1
	case err != nil:
		fmt.Fprintln(stderr, err)
		return 2
	}
	return 0
}

type cli struct {
	dir    string
	cfg    *schema.Config
	stdin  io.Reader
	stdout io.Writer
}

func (c *cli) print(v any) error {
	enc := json.NewEncoder(c.stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func noArgs(name string, args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("%s takes no arguments", name)
	}
	return nil
}

func (c *cli) schema(args []string) error {
	if err := noArgs("schema", args); err != nil {
		return err
	}
	return c.print(c.cfg)
}

// fileProblem is a problem in one of the files.
type fileProblem struct {
	File string `json:"file"`
	schema.Problem
}

func (c *cli) check(args []string) error {
	if err := noArgs("check", args); err != nil {
		return err
	}
	var out struct {
		Errors   []string      `json:"errors"`
		Problems []fileProblem `json:"problems"`
	}
	out.Errors, out.Problems = []string{}, []fileProblem{}
	for _, f := range c.cfg.Files {
		_, vs, err := c.read(&f)
		if err != nil {
			out.Errors = append(out.Errors, err.Error())
			continue
		}
		for _, p := range schema.Check(f.Fields, vs) {
			out.Problems = append(out.Problems, fileProblem{f.Path, p})
		}
	}
	if err := c.print(out); err != nil {
		return err
	}
	if len(out.Errors) > 0 || len(out.Problems) > 0 {
		return errProblems
	}
	return nil
}

func (c *cli) file(path string) (*schema.File, error) {
	for i := range c.cfg.Files {
		if c.cfg.Files[i].Path == path {
			return &c.cfg.Files[i], nil
		}
	}
	return nil, fmt.Errorf("%s is not a file of the configuration", path)
}

func (c *cli) read(f *schema.File) (*tomledit.Document, schema.Values, error) {
	b, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(f.Path)))
	if err != nil {
		return nil, nil, err
	}
	doc, err := tomledit.Parse(b)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", f.Path, err)
	}
	vs, err := doc.Read(f.Fields)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", f.Path, err)
	}
	return doc, vs, nil
}

func (c *cli) get(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: get <path>")
	}
	f, err := c.file(args[0])
	if err != nil {
		return err
	}
	_, vs, err := c.read(f)
	if err != nil {
		return err
	}
	return c.print(vs)
}

func (c *cli) set(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("n", false, "print the difference without writing the file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: set [-n] <path>")
	}
	f, err := c.file(fs.Arg(0))
	if err != nil {
		return err
	}
	in, err := io.ReadAll(c.stdin)
	if err != nil {
		return err
	}
	vs, problems, err := schema.DecodeJSON(f.Fields, in)
	if err != nil {
		return fmt.Errorf("reading values: %w", err)
	}
	problems = append(problems, schema.Check(f.Fields, vs)...)

	var out struct {
		Changed  bool             `json:"changed"`
		Diff     string           `json:"diff"`
		Problems []schema.Problem `json:"problems"`
	}
	out.Problems = []schema.Problem{}
	if len(problems) > 0 {
		out.Problems = problems
		if err := c.print(out); err != nil {
			return err
		}
		return errProblems
	}

	doc, _, err := c.read(f)
	if err != nil {
		return err
	}
	before := doc.Bytes()
	if err := doc.Apply(f.Fields, vs); err != nil {
		return fmt.Errorf("%s: %w", f.Path, err)
	}
	after := doc.Bytes()
	out.Diff = udiff.Unified("a/"+f.Path, "b/"+f.Path, string(before), string(after))
	out.Changed = out.Diff != ""
	if out.Changed && !*dryRun {
		name := filepath.Join(c.dir, filepath.FromSlash(f.Path))
		if err := writeFile(name, after); err != nil {
			return err
		}
	}
	return c.print(out)
}

// writeFile replaces a file through a temporary file in the same
// directory, so that it is never left half-written.
func writeFile(name string, b []byte) error {
	info, err := os.Stat(name)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(name), "."+filepath.Base(name)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), name)
}
