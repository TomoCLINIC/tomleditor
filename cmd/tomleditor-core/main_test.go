package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// site copies examples/site to a temporary directory.
func site(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../examples/site")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runCore(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestCheck(t *testing.T) {
	dir := site(t)
	if code, out, errOut := runCore(t, "", "-C", dir, "check"); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}

	if err := os.WriteFile(filepath.Join(dir, "_data/info.toml"), []byte("name = \"\"\nsince = \"2026\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCore(t, "", "-C", dir, "check")
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{`"_data/info.toml: since: must be an integer`} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestGetSet(t *testing.T) {
	dir := site(t)
	code, got, errOut := runCore(t, "", "-C", dir, "get", "_data/hours.toml")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	var vs map[string]any
	if err := json.Unmarshal([]byte(got), &vs); err != nil {
		t.Fatal(err)
	}
	closed := vs["closed"].([]any)
	vs["closed"] = append(closed[1:], map[string]any{"date": "2027-02-01", "type": "休業", "note": ""})
	in, _ := json.Marshal(vs)

	name := filepath.Join(dir, "_data/hours.toml")
	before, _ := os.ReadFile(name)

	// -n prints the difference but does not write.
	code, out, errOut := runCore(t, string(in), "-C", dir, "set", "-n", "_data/hours.toml")
	if code != 0 {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	var res struct {
		Changed bool
		Diff    string
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	if !res.Changed || !strings.Contains(res.Diff, "-note = \"年末年始\"") || !strings.Contains(res.Diff, "+date = 2027-02-01") {
		t.Errorf("diff:\n%s", res.Diff)
	}
	if after, _ := os.ReadFile(name); !bytes.Equal(before, after) {
		t.Error("set -n wrote the file")
	}

	if code, out, errOut := runCore(t, string(in), "-C", dir, "set", "_data/hours.toml"); code != 0 {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	want := `# 営業時間の下に表示する注意書き
notes = [
  "定休日：月曜",
  "ラストオーダーは閉店の30分前です。",
]

# 臨時休業・営業時間の変更
#   終わった予定は消してもかまいません。
[[closed]]
date = 2027-01-10
type = "時間変更"
note = "15時まで" # 臨時

[[closed]]
date = 2027-02-01
type = "休業"
note = ""
`
	if after, _ := os.ReadFile(name); string(after) != want {
		t.Errorf("file:\n%s", after)
	}
}

func TestSetProblems(t *testing.T) {
	dir := site(t)
	code, out, _ := runCore(t, `{"name": "", "since": 2026}`, "-C", dir, "set", "_data/info.toml")
	if code != 1 || !strings.Contains(out, `"code": "required"`) {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

func TestErrors(t *testing.T) {
	dir := site(t)
	for _, args := range [][]string{
		{"-C", dir},
		{"-C", dir, "nope"},
		{"-C", dir, "get"},
		{"-C", dir, "get", "_data/other.toml"},
		{"-C", t.TempDir(), "check"},
	} {
		if code, _, _ := runCore(t, "", args...); code != 2 {
			t.Errorf("%q: exit %d, want 2", args, code)
		}
	}
}
