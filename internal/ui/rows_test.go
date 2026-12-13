package ui

import (
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/TomoCLINIC/tomleditor/internal/app"
	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

func TestBuildRows(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../examples/site")); err != nil {
		t.Fatal(err)
	}
	e := app.Open(dir)
	if e.Err != nil {
		t.Fatal(e.Err)
	}
	// Add a news item older than the existing one: it is listed after it
	// (sort = date desc), but stays at index 1 in the file.
	i := e.AddElement(e.Files[0], app.Path{"news"})
	e.Set(e.Files[0], app.Path{"news", i, "date"}, mustDate("2026-01-01"))
	e.Set(e.Files[0], app.Path{"news", i, "title"}, "old")

	var got []string
	for _, r := range buildRows(e.Files[0], "en") {
		got = append(got, fmt.Sprintf("%d %d %s %s", r.kind, r.level, r.path, r.label))
	}
	want := []string{
		"1 0 news News",
		"2 1 news[0] 2026-12-01  ホームページを公開しました",
		"0 2 news[0].date Date",
		"0 2 news[0].title Title",
		"0 2 news[0].body Body",
		"2 1 news[1] 2026-01-01  old",
		"0 2 news[1].date Date",
		"0 2 news[1].title Title",
		"0 2 news[1].body Body",
		"3 1 news News",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%q\nwant:\n%q", got, want)
	}

	got = nil
	for _, r := range buildRows(e.Files[1], "ja") {
		if r.kind == rowElement {
			got = append(got, r.label)
		}
	}
	if want := []string{"2026-12-29  2027-01-03  休業", "2027-01-10  時間変更  15時まで"}; !reflect.DeepEqual(got, want) {
		t.Errorf("summaries = %q", got)
	}
	got = nil
	for _, r := range buildRows(e.Files[1], "en") {
		if r.kind == rowElement {
			got = append(got, r.label)
		}
	}
	if want := []string{"2026-12-29  2027-01-03  Closed", "2027-01-10  Changed hours  15時まで"}; !reflect.DeepEqual(got, want) {
		t.Errorf("summaries in English = %q", got)
	}
}

var dateField = schema.Field{Type: schema.Date}

func mustDate(s string) any {
	v, err := parseValue(&dateField, s)
	if err != "" {
		panic(err)
	}
	return v
}
