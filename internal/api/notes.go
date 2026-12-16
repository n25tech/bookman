package api

import (
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/n25tech/bookman/internal/db"
)

const maxNoteBody = 100_000

func (s *Server) notes(w http.ResponseWriter, r *http.Request) {
	b, ok := s.loadBook(w, r)
	if !ok {
		return
	}
	list, err := s.DB.Notes(r.Context(), userFrom(r).ID, b.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createNote(w http.ResponseWriter, r *http.Request) {
	b, ok := s.loadBook(w, r)
	if !ok {
		return
	}
	var n db.Note
	if !readJSON(w, r, maxJSONBody, &n) {
		return
	}
	if len(n.BodyMD) > maxNoteBody {
		writeError(w, http.StatusBadRequest, "note too long")
		return
	}
	if n.ClientID != nil && (*n.ClientID == "" || len(*n.ClientID) > 64) {
		writeError(w, http.StatusBadRequest, "invalid client_id")
		return
	}
	n.BookID = b.ID
	note, created, err := s.DB.CreateNote(r.Context(), userFrom(r).ID, n)
	if err != nil {
		serverError(w, r, err)
		return
	}
	if !created {
		// A retry of a create that already went through.
		writeJSON(w, http.StatusOK, note)
		return
	}
	writeJSON(w, http.StatusCreated, note)
}

func (s *Server) updateNote(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var p db.NotePatch
	if !readJSON(w, r, maxJSONBody, &p) {
		return
	}
	if p.BodyMD != nil && len(*p.BodyMD) > maxNoteBody {
		writeError(w, http.StatusBadRequest, "note too long")
		return
	}
	n, err := s.DB.UpdateNote(r.Context(), userFrom(r).ID, id, p)
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) deleteNote(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	del := true
	n, err := s.DB.UpdateNote(r.Context(), userFrom(r).ID, id, db.NotePatch{Deleted: &del})
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) exportNotes(w http.ResponseWriter, r *http.Request) {
	b, ok := s.loadBook(w, r)
	if !ok {
		return
	}
	list, err := s.DB.Notes(r.Context(), userFrom(r).ID, b.ID)
	if err != nil {
		serverError(w, r, err)
		return
	}
	md := NotesMarkdown(b, list)
	name := strings.TrimSuffix(filepath.Base(b.Path), filepath.Ext(b.Path)) + " - notes.md"
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Write([]byte(md))
}

// Page links inside notes: [[p. 42]] (or [[42]], [[page 42]]) and [label](#page=42).
var (
	pageRef   = regexp.MustCompile(`\[\[\s*(?:(?i:p\.?|page)\s*)?(\d+)\s*\]\]`)
	pageLabel = regexp.MustCompile(`\[([^\]]+)\]\(#page=(\d+)\)`)
)

// plainPageLinks turns page links into plain text for the Markdown export.
func plainPageLinks(s string) string {
	s = pageLabel.ReplaceAllString(s, "$1 (p. $2)")
	return pageRef.ReplaceAllString(s, "p. $1")
}

// NotesMarkdown renders a book's notes as one Markdown document.
func NotesMarkdown(b db.Book, notes []db.Note) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s\n\n", b.Title)
	if b.Author != "" {
		fmt.Fprintf(&sb, "*%s*\n\n", b.Author)
	}
	fmt.Fprintf(&sb, "%d notes, exported %s\n", len(notes), time.Now().Format("2006-01-02"))
	if len(notes) > 0 {
		sb.WriteString("\n## Book notes\n")
	}
	for _, n := range notes {
		if body := strings.TrimSpace(n.BodyMD); body != "" {
			sb.WriteString("\n" + plainPageLinks(body) + "\n")
		}
	}
	return sb.String()
}
