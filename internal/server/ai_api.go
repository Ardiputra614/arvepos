package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan app/api/v1/ai/chat (aplikasi HP/komputer, token) dan app/api/ai/chat (browser: sesi cookie atau pengunjung halaman utama).

func (s *Server) apiAIChatGet(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	if !s.store.AIEnabled() || !core.AIAllowedFor(a.User) {
		c.JSON(200, gin.H{"enabled": false, "messages": []any{}, "remaining": 0})
		return
	}
	o := core.ChatOwner{User: a.User, Play: isPlayStoreApp(c)}
	now := core.Now()
	c.JSON(200, gin.H{"enabled": true, "name": s.store.AISettings().AssistantName, "messages": s.store.ChatHistory(o, 40, now), "remaining": s.store.RemainingToday(o, now)})
}

type aiBody struct {
	Message   json.RawMessage `json:"message"`
	Reset     json.RawMessage `json:"reset"`
	VisitorID json.RawMessage `json:"visitorId"`
}

func jsonString(r json.RawMessage) (string, bool) {
	var v string
	if len(r) == 0 || json.Unmarshal(r, &v) != nil {
		return "", false
	}
	return v, true
}

func (s *Server) aiRespond(c *gin.Context, o core.ChatOwner, b aiBody, v1 bool) {
	if string(b.Reset) == "true" {
		s.store.ResetChat(o)
		c.JSON(200, gin.H{"ok": true, "messages": []any{}, "remaining": s.store.RemainingToday(o, core.Now())})
		return
	}
	msg, ok := jsonString(b.Message)
	if !ok || core.JSLen(msg) > core.MaxQuestion*2 {
		if v1 {
			apiError(c, 400, "invalid_request", "Pesan tidak valid.")
		} else {
			c.JSON(400, gin.H{"error": "Pesan tidak valid."})
		}
		return
	}
	reply, remaining, err := s.store.AskAI(o, msg, publicBaseURL(c))
	if err != nil {
		text := err.Error()
		var be core.BusinessError
		if !errors.As(err, &be) {
			text = "Asisten sedang bermasalah. Coba lagi sebentar lagi."
		}
		if v1 {
			apiError(c, 422, "rejected", text)
		} else {
			c.JSON(422, gin.H{"error": text, "remaining": remaining})
		}
		return
	}
	c.JSON(200, gin.H{"ok": true, "reply": reply, "remaining": remaining})
}

func (s *Server) apiAIChatPost(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	if !s.store.AIEnabled() {
		apiError(c, 404, "not_found", "Asisten belum aktif.")
		return
	}
	if !core.AIAllowedFor(a.User) {
		apiError(c, 403, "forbidden", core.AIOwnerOnlyMessage)
		return
	}
	var raw json.RawMessage
	// Sama dengan Next.js: objek atau array diterima (array → pesan tidak valid).
	if !readJSON(c, &raw) || !jsonContainer(raw) {
		apiError(c, 400, "invalid_request", "Body harus JSON.")
		return
	}
	var b aiBody
	_ = json.Unmarshal(raw, &b)
	s.aiRespond(c, core.ChatOwner{User: a.User, Play: isPlayStoreApp(c)}, b, true)
}

func jsonContainer(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && (t[0] == '{' || t[0] == '[')
}

func isJSONObject(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && t[0] == '{'
}

// optionalUser: pengguna dari cookie sesi bila ada dan masih berlaku; nil bila tidak (tanpa membalas error).
func (s *Server) optionalUser(c *gin.Context) *core.CurrentUser {
	ck, err := c.Cookie(core.SessionCookie)
	if err != nil || ck == "" {
		return nil
	}
	now := core.Now()
	p, err := core.VerifySession(s.secret, ck, now)
	if err != nil {
		return nil
	}
	x, err := s.store.LoadSession(p.UserID, p.TenantID, p.Jti, now)
	if err != nil || x == nil || x.Revoked || p.PV != core.PasswordVersion(x.Hash) {
		return nil
	}
	c.Set(sessionTenants, []*core.Tenant{x.Tenant, x.Company})
	return x.User
}

// sessionTenants: kunci konteks gin untuk baris toko yang terbaca saat memeriksa login.
const sessionTenants = "pos:tenants"

// reading: Server untuk permintaan ini saja yang memakai lagi baris toko dari pemeriksaan login, tanpa menanyakannya
// berulang ke database. Hanya untuk permintaan yang membaca data (halaman dan layar), bukan aksi yang mengubah data.
func (s *Server) reading(c *gin.Context) *Server {
	v, ok := c.Get(sessionTenants)
	if !ok {
		return s
	}
	r := *s
	r.store = s.store.WithTenants(v.([]*core.Tenant)...)
	return &r
}

// fresh: kebalikan reading, untuk bagian halaman yang bisa mengubah data toko (mis. mengecek pembayaran).
func (s *Server) fresh() *Server {
	r := *s
	r.store = s.store.WithTenants()
	return &r
}

func (s *Server) webAIOwner(c *gin.Context, visitor json.RawMessage, visitorQuery string, fromQuery bool) *core.ChatOwner {
	if u := s.optionalUser(c); u != nil {
		// Pengguna toko selain owner tidak memakai asisten (juga tidak sebagai pengunjung).
		if !s.store.AIEnabled() || !core.AIAllowedFor(u) {
			return nil
		}
		return &core.ChatOwner{User: u}
	}
	v := visitorQuery
	if !fromQuery {
		var ok bool
		if v, ok = jsonString(visitor); !ok {
			return nil
		}
	}
	if !core.IsVisitorID(v) || !s.store.AIPublicEnabled() {
		return nil
	}
	return &core.ChatOwner{VisitorID: v}
}

func scopeOf(o *core.ChatOwner) string {
	if o.User != nil {
		return "APP"
	}
	return "PUBLIC"
}

func (s *Server) webAIChatGet(c *gin.Context) {
	o := s.webAIOwner(c, nil, c.Query("visitorId"), true)
	if o == nil {
		c.JSON(200, gin.H{"enabled": false})
		return
	}
	now := core.Now()
	c.JSON(200, gin.H{"enabled": true, "name": s.store.AISettings().AssistantName, "scope": scopeOf(o), "messages": s.store.ChatHistory(*o, 40, now), "remaining": s.store.RemainingToday(*o, now)})
}

const aiMaxBody = 1 << 20

func (s *Server) webAIChatPost(c *gin.Context) {
	// Sesi cookie hanya dari situs ini sendiri (Origin wajib cocok bila dikirim).
	if o := c.GetHeader("Origin"); o != "" && !sameOrigin(c) {
		c.JSON(403, gin.H{"error": "Asal permintaan tidak dikenal."})
		return
	}
	if c.Request.ContentLength > aiMaxBody {
		c.JSON(413, gin.H{"error": "Body terlalu besar."})
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, aiMaxBody+1))
	if err == nil && len(body) > aiMaxBody {
		c.JSON(413, gin.H{"error": "Body terlalu besar."})
		return
	}
	var raw json.RawMessage
	if err != nil || json.Unmarshal(body, &raw) != nil {
		c.JSON(400, gin.H{"error": "Body harus JSON."})
		return
	}
	if !isJSONObject(raw) {
		c.JSON(400, gin.H{"error": "Body harus berupa objek JSON."})
		return
	}
	var b aiBody
	_ = json.Unmarshal(raw, &b)
	o := s.webAIOwner(c, b.VisitorID, "", false)
	if o == nil {
		c.JSON(404, gin.H{"error": "Asisten belum aktif."})
		return
	}
	if o.User == nil {
		if ok, _ := s.limit.Hit("ai-public:"+clientIP(c), 20, 10*time.Minute); !ok {
			c.JSON(429, gin.H{"error": "Terlalu banyak pertanyaan. Coba lagi beberapa menit lagi."})
			return
		}
	}
	s.aiRespond(c, *o, b, false)
}
