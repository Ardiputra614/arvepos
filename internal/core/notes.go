package core

import (
	"database/sql"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

// Padanan lib/notes.ts: catatan tim/pribadi untuk semua peran.

const (
	NoteTitleMax       = 120
	NoteBodyMax        = 10_000
	maxNotesPerTenant  = 5000
	ErrNoteNotFoundMsg = "Catatan tidak ditemukan"
)

// JSLen: panjang string seperti .length di JavaScript (unit UTF-16).
func JSLen(s string) int { return len(utf16.Encode([]rune(s))) }

type noteRow struct {
	ID, TenantID       string
	UserID, Title      *string
	Body               string
	IsPrivate, Pinned  bool
	CreatedAt, Updated time.Time
	Author             *string
}

type NoteView struct {
	ID        string  `json:"id"`
	Title     *string `json:"title"`
	Body      string  `json:"body"`
	IsPrivate bool    `json:"isPrivate"`
	Pinned    bool    `json:"pinned"`
	Author    *string `json:"author"`
	Mine      bool    `json:"mine"`
	CanEdit   bool    `json:"canEdit"`
	CreatedAt JSTime  `json:"createdAt"`
	UpdatedAt JSTime  `json:"updatedAt"`
}

// NoteInput: hanya kunci yang dikirim yang terisi (nil = tidak dikirim).
type NoteInput struct {
	Title, Body       *string
	IsPrivate, Pinned *bool
}

func noteCanEdit(actor *CurrentUser, n *noteRow) bool {
	if n.UserID != nil && *n.UserID == actor.ID {
		return true
	}
	return !n.IsPrivate && (actor.Role == "OWNER" || actor.Role == "ADMIN")
}

func noteView(actor *CurrentUser, n *noteRow) NoteView {
	return NoteView{ID: n.ID, Title: n.Title, Body: n.Body, IsPrivate: n.IsPrivate, Pinned: n.Pinned, Author: n.Author,
		Mine: n.UserID != nil && *n.UserID == actor.ID, CanEdit: noteCanEdit(actor, n), CreatedAt: JSTime(n.CreatedAt), UpdatedAt: JSTime(n.Updated)}
}

const noteSelect = `SELECT n.id, n.tenant_id, n.user_id, n.title, n.body, n.is_private, n.pinned, n.created_at, n.updated_at, u.name
	FROM notes n LEFT JOIN users u ON n.user_id = u.id WHERE n.tenant_id = ? AND (n.is_private = 0 OR n.user_id = ?)`

func scanNote(sc scanner) (*noteRow, error) {
	var n noteRow
	var c, u int64
	if err := sc.Scan(&n.ID, &n.TenantID, &n.UserID, &n.Title, &n.Body, &n.IsPrivate, &n.Pinned, &c, &u, &n.Author); err != nil {
		return nil, err
	}
	n.CreatedAt, n.Updated = time.Unix(c, 0), time.Unix(u, 0)
	return &n, nil
}

// ListNotes: disematkan dulu, lalu yang terakhir diubah. Cari di judul dan isi.
func (s *Store) ListNotes(actor *CurrentUser, q, only string, limit, offset int) []NoteView {
	q = strings.NewReplacer("%", "", "_", "").Replace(q)
	q = strings.TrimSpace(q)
	if r := []rune(q); len(r) > 100 {
		q = string(r[:100])
	}
	where, args := noteSelect, []any{actor.TenantID, actor.ID}
	if q != "" {
		where += ` AND (lower(n.title) LIKE lower(?) OR lower(n.body) LIKE lower(?))`
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	switch only {
	case "mine":
		where += ` AND n.user_id = ?`
		args = append(args, actor.ID)
	case "team":
		where += ` AND n.is_private = 0`
	}
	limit = min(max(limit, 1), 200)
	rows, err := s.DB.Query(where+` ORDER BY n.pinned DESC, n.updated_at DESC, n.rowid DESC LIMIT ? OFFSET ?`, append(args, limit, max(offset, 0))...)
	out := []NoteView{}
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		if n, err := scanNote(rows); err == nil {
			out = append(out, noteView(actor, n))
		}
	}
	return out
}

func (s *Store) noteByID(actor *CurrentUser, id string) *noteRow {
	n, err := scanNote(s.DB.QueryRow(noteSelect+` AND n.id = ?`, actor.TenantID, actor.ID, id))
	if err != nil {
		return nil
	}
	return n
}

func (s *Store) GetNote(actor *CurrentUser, id string) *NoteView {
	n := s.noteByID(actor, id)
	if n == nil {
		return nil
	}
	v := noteView(actor, n)
	return &v
}

// SaveNote: id kosong = catatan baru.
func (s *Store) SaveNote(actor *CurrentUser, id string, d NoteInput) (*NoteView, error) {
	var title *string
	if d.Title != nil {
		if t := strings.TrimSpace(*d.Title); t != "" {
			title = &t
		}
	}
	var body *string
	if d.Body != nil {
		b := strings.TrimRightFunc(strings.ReplaceAll(*d.Body, "\r\n", "\n"), unicode.IsSpace)
		body = &b
	}
	now := Now()
	if id == "" {
		if title == nil && (body == nil || strings.TrimSpace(*body) == "") {
			return nil, BusinessError("Isi judul atau catatan dulu")
		}
		var count int
		s.DB.QueryRow(`SELECT count(*) FROM notes WHERE tenant_id = ?`, actor.TenantID).Scan(&count)
		if count >= maxNotesPerTenant {
			return nil, BusinessError("Jumlah catatan sudah maksimal. Hapus catatan lama dulu.")
		}
		b := ""
		if body != nil {
			b = *body
		}
		priv := d.IsPrivate != nil && *d.IsPrivate
		pinned := d.Pinned != nil && *d.Pinned
		uid, name := actor.ID, actor.Name
		n := noteRow{ID: NewUUID(), TenantID: actor.TenantID, UserID: &uid, Title: title, Body: b, IsPrivate: priv, Pinned: pinned,
			CreatedAt: time.Unix(now.Unix(), 0), Updated: time.Unix(now.Unix(), 0), Author: &name}
		if _, err := s.DB.Exec(`INSERT INTO notes (id, tenant_id, user_id, title, body, is_private, pinned, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			n.ID, n.TenantID, uid, title, b, priv, pinned, now.Unix(), now.Unix()); err != nil {
			return nil, asBusiness(err, "Catatan gagal disimpan", "simpan catatan gagal")
		}
		v := noteView(actor, &n)
		return &v, nil
	}
	n := s.noteByID(actor, id)
	if n == nil {
		return nil, BusinessError(ErrNoteNotFoundMsg)
	}
	if !noteCanEdit(actor, n) {
		return nil, BusinessError("Hanya penulis atau Owner/Admin yang bisa mengubah catatan ini.")
	}
	mine := n.UserID != nil && *n.UserID == actor.ID
	if d.IsPrivate != nil && *d.IsPrivate != n.IsPrivate && !mine {
		return nil, BusinessError("Hanya penulis yang bisa mengubah catatan menjadi pribadi.")
	}
	next := *n
	if d.Title != nil {
		next.Title = title
	}
	if body != nil {
		next.Body = *body
	}
	if d.IsPrivate != nil {
		next.IsPrivate = *d.IsPrivate
	}
	if d.Pinned != nil {
		next.Pinned = *d.Pinned
	}
	if next.Title == nil && strings.TrimSpace(next.Body) == "" {
		return nil, BusinessError("Catatan tidak boleh kosong. Hapus saja jika tidak dipakai.")
	}
	strEq := func(a, b *string) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
	changed := !strEq(next.Title, n.Title) || next.Body != n.Body || next.IsPrivate != n.IsPrivate
	q := `UPDATE notes SET title = ?, body = ?, is_private = ?, pinned = ?`
	args := []any{next.Title, next.Body, next.IsPrivate, next.Pinned}
	if changed {
		q += `, updated_at = ?`
		args = append(args, now.Unix())
		next.Updated = time.Unix(now.Unix(), 0)
	}
	if _, err := s.DB.Exec(q+` WHERE id = ? AND tenant_id = ?`, append(args, id, actor.TenantID)...); err != nil {
		return nil, asBusiness(err, "Catatan gagal disimpan", "ubah catatan gagal")
	}
	v := noteView(actor, &next)
	return &v, nil
}

func (s *Store) DeleteNote(actor *CurrentUser, id string) error {
	n := s.noteByID(actor, id)
	if n == nil {
		return BusinessError(ErrNoteNotFoundMsg)
	}
	if !noteCanEdit(actor, n) {
		return BusinessError("Hanya penulis atau Owner/Admin yang bisa menghapus catatan ini.")
	}
	_, err := s.DB.Exec(`DELETE FROM notes WHERE id = ? AND tenant_id = ?`, id, actor.TenantID)
	if err != nil && err != sql.ErrNoRows {
		return asBusiness(err, "Catatan gagal dihapus", "hapus catatan gagal")
	}
	return nil
}
