package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Jembatan aplikasi HP ke halaman dan aksi web yang belum punya endpoint /api/v1 sendiri. Aplikasi memanggil
// fungsi server yang SAMA dengan web (izin peran, validasi, batas paket ikut sama), memakai token perangkat.
// Hanya nama di daftar putih yang bisa dipanggil.
//
//	GET  /api/v1/app/page/:name    → {"data": ...}
//	POST /api/v1/app/action/:name  → body JSON objek berisi field form → {"ok": true, ...hasil} atau 422/403
//	POST /api/v1/me/password       → ganti password sendiri; HP ini tetap masuk, perangkat lain dikeluarkan.

var appPages = map[string]bool{"promos": true, "settings": true, "topup-saldo": true, "queue-settings": true, "customers": true}

var appActions = map[string]bool{
	"settings.saveFeatures": true, "settings.saveReceiptLogo": true, "settings.clearSampleData": true,
	"topup.startDeposit": true, "topup.checkDeposits": true, "topup.submitWithdrawal": true, "topup.cancelMyWithdrawal": true, "topup.saveMarkup": true,
	"queue.saveQueueSettings": true, "queue.resetQueueKey": true,
	"promos.save": true, "promos.toggle": true, "promos.delete": true, "profile.setPin": true, "settings.savePos": true,
}

func (s *Server) appPage(c *gin.Context) {
	name := c.Param("name")
	if !appPages[name] {
		apiError(c, 404, "not_found", "Halaman tidak dikenal.")
		return
	}
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	if ok, retry := s.limit.Hit("app:page:"+a.User.ID, 120, time.Minute); !ok {
		c.Header("Retry-After", itoa(retry))
		apiError(c, 429, "rate_limited", "Terlalu banyak permintaan. Coba lagi sebentar lagi.")
		return
	}
	data, err := pages[name].fn(&pageCtx{s: s.reading(c), c: c, U: a.User, Now: core.Now()})
	if err != nil {
		var rd pageRedirect
		if errors.As(err, &rd) {
			apiError(c, 403, "forbidden", "Kamu tidak punya izin untuk halaman ini.")
			return
		}
		slog.Error("[app] halaman gagal", "name", name, "err", err)
		apiError(c, 500, "internal", "Data gagal dimuat.")
		return
	}
	c.JSON(200, gin.H{"data": data})
}

func (s *Server) appAction(c *gin.Context) {
	name := c.Param("name")
	if !appActions[name] {
		apiError(c, 404, "not_found", "Aksi tidak dikenal.")
		return
	}
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	if ok, retry := s.limit.Hit("web:action:"+a.User.ID, 120, time.Minute); !ok {
		c.Header("Retry-After", itoa(retry))
		apiError(c, 429, "rate_limited", "Terlalu banyak permintaan. Coba lagi sebentar lagi.")
		return
	}
	var raw map[string]json.RawMessage
	if !readJSON(c, &raw) || raw == nil {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	// Field form seperti dari browser: true → "on", false/null dilewati, daftar teks → beberapa nilai.
	r := &webReq{U: a.User, F: core.FormFromJSON(raw), all: map[string][]string{}, c: c}
	for k, v := range r.F {
		r.all[k] = []string{v}
	}
	for k, v := range raw {
		if t := bytes.TrimSpace(v); len(t) > 0 && t[0] == '[' {
			var list []string
			if json.Unmarshal(t, &list) == nil {
				r.all[k] = list
				if len(list) > 0 {
					r.F[k] = list[0]
				} else {
					delete(r.F, k)
				}
			}
		}
	}
	res, err := webActions[name](s, r)
	if err != nil {
		var th webThrow
		var rd webRedirect
		switch {
		case errors.As(err, &rd):
			// Mis. isi saldo: alamat halaman bayar iPaymu dibuka aplikasi di browser.
			c.JSON(200, gin.H{"ok": true, "redirect": string(rd)})
		case errors.As(err, &th):
			apiError(c, 403, "forbidden", string(th))
		default:
			slog.Error("[app] aksi gagal", "name", name, "err", err)
			apiError(c, 500, "internal", "Aksi gagal dijalankan. Coba lagi.")
		}
		return
	}
	out := gin.H{"ok": true}
	if m, ok := res.(gin.H); ok {
		if e, _ := m["error"].(string); e != "" {
			apiError(c, 422, "rejected", e)
			return
		}
		for k, v := range m {
			if k == "ok" {
				if msg, isText := v.(string); isText {
					out["message"] = msg // pesan sukses dari aksi web
				}
				continue
			}
			out[k] = v
		}
	} else if m, ok := res.(map[string]any); ok {
		if e, _ := m["error"].(string); e != "" {
			apiError(c, 422, "rejected", e)
			return
		}
		for k, v := range m {
			if k == "ok" {
				if msg, isText := v.(string); isText {
					out["message"] = msg // pesan sukses dari aksi web
				}
				continue
			}
			out[k] = v
		}
	}
	c.JSON(200, out)
}

// appChangePassword: ganti password sendiri dari aplikasi. Token HP ini diperbarui supaya tetap masuk;
// HP dan browser lain dikeluarkan (sama dengan web).
func (s *Server) appChangePassword(c *gin.Context) {
	a := s.authenticate(c, "")
	if a == nil {
		return
	}
	var body map[string]json.RawMessage
	if !readJSON(c, &body) || body == nil {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	f := core.FormFromJSON(body)
	msg, hash, err := s.store.ChangeOwnPassword(a.User, f["current"], f["password"], f["confirm"], s.limitFn())
	if err != nil {
		apiError(c, 422, "rejected", err.Error())
		return
	}
	if a.TokenKind != "SESSION" && a.TokenID != "" {
		_, _ = s.db.Exec(`UPDATE api_tokens SET password_version = ? WHERE id = ?`, core.PasswordVersion(hash), a.TokenID)
	}
	c.JSON(200, gin.H{"ok": true, "message": strings.Replace(msg, "HP dan browser lain", "HP lain dan browser", 1)})
}
