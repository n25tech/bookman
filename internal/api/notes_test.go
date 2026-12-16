package api

import (
	"strings"
	"testing"

	"github.com/n25tech/bookman/internal/db"
)

func TestPlainPageLinks(t *testing.T) {
	cases := map[string]string{
		"see [[p. 42]]":                 "see p. 42",
		"[[42]] and [[Page 7]] [[p12]]": "p. 42 and p. 7 p. 12",
		"[ch. 3](#page=10) end":         "ch. 3 (p. 10) end",
		"[[not a page]] [x](https://e)": "[[not a page]] [x](https://e)",
	}
	for in, want := range cases {
		if got := plainPageLinks(in); got != want {
			t.Errorf("plainPageLinks(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNotesMarkdown(t *testing.T) {
	book := db.Book{Title: "Dune", Author: "Frank Herbert"}
	md := NotesMarkdown(book, []db.Note{
		{BodyMD: "First thought."},
		{BodyMD: "See [[p. 12]] and [appendix](#page=400)."},
	})
	if !strings.Contains(md, "# Dune\n\n*Frank Herbert*\n\n2 notes, exported ") {
		t.Fatalf("unexpected header:\n%s", md)
	}
	if !strings.Contains(md, "\n## Book notes\n\nFirst thought.\n\nSee p. 12 and appendix (p. 400).\n") {
		t.Fatalf("unexpected body:\n%s", md)
	}
}
