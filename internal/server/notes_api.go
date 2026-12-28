package server

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan app/api/v1/notes dan notes/[id]. Semua peran boleh memakai catatan.

func (s *Server) apiNotesList(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	s = s.reading(c)
	only := c.Query("only")
	if only != "mine" && only != "team" {
		only = ""
	}
	c.JSON(200, gin.H{"items": s.store.ListNotes(a.User, c.Query("q"), only, parseLimit(c.Query("limit"), 100, 200), parseOffset(c.Query("offset")))})
}

// noteInput: memeriksa body seperti noteInputSchema (strict). ok=false → 400 (bukan JSON objek), msg → 422.
func noteInput(c *gin.Context) (in core.NoteInput, msg string, ok bool) {
	var raw json.RawMessage
	if !readJSON(c, &raw) {
		return in, "", false
	}
	t := strings.TrimSpace(string(raw))
	if t == "null" || (t[0] != '{' && t[0] != '[') {
		return in, "", false
	}
	if t[0] == '[' {
		return in, "Invalid input: expected object, received array", true
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return in, "Invalid input: expected object, received array", true
	}
	// Pesan galat sama dengan noteInputSchema (zod, .strict()): galat field dulu, lalu kunci tak dikenal.
	str := func(k string, max int, trim bool, tooLong string) (*string, string) {
		v, has := m[k]
		if !has {
			return nil, ""
		}
		var s string
		if json.Unmarshal(v, &s) != nil || string(v) == "null" {
			return nil, "Invalid input: expected string, received " + jsonTypeName(v)
		}
		check := s
		if trim {
			check = strings.TrimSpace(s)
		}
		if utf8.RuneCountInString(check) > max {
			return nil, tooLong
		}
		return &s, ""
	}
	boolean := func(k string) (*bool, string) {
		v, has := m[k]
		if !has {
			return nil, ""
		}
		var b bool
		if string(v) == "null" || json.Unmarshal(v, &b) != nil {
			return nil, "Invalid input: expected boolean, received " + jsonTypeName(v)
		}
		return &b, ""
	}
	var e1, e2, e3, e4 string
	in.Title, e1 = str("title", core.NoteTitleMax, true, "Judul maksimal 120 karakter")
	in.Body, e2 = str("body", core.NoteBodyMax, false, "Isi catatan maksimal 10.000 karakter")
	in.IsPrivate, e3 = boolean("isPrivate")
	in.Pinned, e4 = boolean("pinned")
	for _, e := range []string{e1, e2, e3, e4} {
		if e != "" {
			return in, e, true
		}
	}
	var unknown []string
	for _, k := range jsonObjectKeys(raw) {
		if k != "title" && k != "body" && k != "isPrivate" && k != "pinned" {
			unknown = append(unknown, strconv.Quote(k))
		}
	}
	switch len(unknown) {
	case 0:
		return in, "", true
	case 1:
		return in, "Unrecognized key: " + unknown[0], true
	default:
		return in, "Unrecognized keys: " + strings.Join(unknown, ", "), true
	}
}

// jsonTypeName: nama jenis nilai seperti di pesan zod (null, number, boolean, array, object, string).
func jsonTypeName(v json.RawMessage) string {
	t := strings.TrimSpace(string(v))
	switch {
	case t == "null":
		return "null"
	case t == "true" || t == "false":
		return "boolean"
	case strings.HasPrefix(t, "["):
		return "array"
	case strings.HasPrefix(t, "{"):
		return "object"
	case strings.HasPrefix(t, `"`):
		return "string"
	default:
		return "number"
	}
}

// jsonObjectKeys: kunci objek JSON sesuai urutan di body (urutan Object.keys di JavaScript untuk kunci bukan angka).
func jsonObjectKeys(raw json.RawMessage) []string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	var keys []string
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return keys
		}
		k, _ := tok.(string)
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			return keys
		}
	}
	return keys
}

func (s *Server) apiNoteCreate(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	in, msg, ok := noteInput(c)
	if !ok {
		apiError(c, 400, "invalid_request", "Body harus JSON.")
		return
	}
	if msg != "" {
		apiError(c, 422, "rejected", msg)
		return
	}
	n, err := s.store.SaveNote(a.User, "", in)
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	c.JSON(201, gin.H{"ok": true, "note": n})
}

func (s *Server) apiNoteGet(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	n := s.store.GetNote(a.User, c.Param("id"))
	if n == nil {
		apiError(c, 404, "not_found", core.ErrNoteNotFoundMsg)
		return
	}
	c.JSON(200, gin.H{"note": n})
}

func (s *Server) apiNotePatch(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	in, msg, ok := noteInput(c)
	if !ok {
		apiError(c, 400, "invalid_request", "Body harus JSON.")
		return
	}
	if msg != "" {
		apiError(c, 422, "rejected", msg)
		return
	}
	n, err := s.store.SaveNote(a.User, c.Param("id"), in)
	if err != nil {
		if err.Error() == core.ErrNoteNotFoundMsg {
			apiError(c, 404, "not_found", err.Error())
		} else {
			apiError(c, 422, "rejected", err.Error())
		}
		return
	}
	c.JSON(200, gin.H{"ok": true, "note": n})
}

func (s *Server) apiNoteDelete(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	if err := s.store.DeleteNote(a.User, c.Param("id")); err != nil {
		if err.Error() == core.ErrNoteNotFoundMsg {
			apiError(c, 404, "not_found", err.Error())
		} else {
			apiError(c, 403, "forbidden", err.Error())
		}
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
