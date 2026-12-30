package core

import (
	"database/sql"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

// Kecepatan muat data. Database bisa berada jauh dari server (mis. Aiven di luar Indonesia): tiap query menempuh satu
// perjalanan bolak-balik, jadi waktu muat halaman kira-kira jumlah query BERURUTAN x jarak. Tiga hal di sini
// menguranginya tanpa membuat data toko basi:
//
//   - globalCache: isi tabel platform_settings dan plans (pengaturan Super Admin, sama untuk semua toko) disimpan di
//     memori dan langsung dibuang saat diubah dari server ini. Data toko (stok, transaksi, pembayaran, pengguna)
//     TIDAK PERNAH disimpan di sini.
//   - WithTenants: baris toko yang sudah dibaca saat memeriksa login dipakai lagi selama permintaan yang sama saja.
//   - Par: query yang tidak saling bergantung dijalankan bersamaan.

// globalTTL: batas umur salinan bila tabelnya diubah dari luar proses ini (mis. langsung lewat psql).
const globalTTL = time.Minute

type globalCache struct {
	mu         sync.Mutex
	settings   map[string]string
	settingsAt time.Time
	plans      []Plan // urut sort, harga
	plansAt    time.Time
	// gen naik tiap kali data diubah, supaya hasil baca yang dimulai sebelum perubahan tidak ikut disimpan.
	gen int
}

// EnableGlobalCache dipanggil sekali oleh server. Perintah pemeliharaan dan pengujian yang membuat Store sendiri tetap
// selalu membaca database.
func (s *Store) EnableGlobalCache() {
	s.global, s.tops = &globalCache{}, &topCache{m: map[string]topEntry{}}
}

// forgetGlobals: wajib dipanggil setelah platform_settings atau plans diubah (setelah commit).
func (s *Store) forgetGlobals() {
	if g := s.global; g != nil {
		g.mu.Lock()
		g.settings, g.plans = nil, nil
		g.gen++
		g.mu.Unlock()
	}
}

// allSettings: seluruh platform_settings; ok=false bila cache mati atau pembacaan gagal.
func (s *Store) allSettings() (map[string]string, bool) {
	g := s.global
	if g == nil {
		return nil, false
	}
	g.mu.Lock()
	m, gen := g.settings, g.gen
	fresh := m != nil && time.Since(g.settingsAt) < globalTTL
	g.mu.Unlock()
	if fresh {
		return m, true
	}
	rows, err := s.DB.Query(`SELECT key, value FROM platform_settings`)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	m = map[string]string{}
	for rows.Next() {
		var k string
		var v sql.NullString
		if rows.Scan(&k, &v) != nil {
			return nil, false
		}
		m[k] = v.String
	}
	if rows.Err() != nil {
		return nil, false
	}
	g.mu.Lock()
	if g.gen == gen {
		g.settings, g.settingsAt = m, time.Now()
	}
	g.mu.Unlock()
	return m, true
}

// allPlans: seluruh tabel plans urut sort lalu harga. Pemanggil tidak boleh mengubah isinya.
func (s *Store) allPlans() ([]Plan, error) {
	g := s.global
	gen := 0
	if g != nil {
		g.mu.Lock()
		p, at := g.plans, g.plansAt
		gen = g.gen
		g.mu.Unlock()
		if p != nil && time.Since(at) < globalTTL {
			return p, nil
		}
	}
	rows, err := s.DB.Query(`SELECT ` + planCols + ` FROM plans ORDER BY sort ASC, price_monthly ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if g != nil && len(out) > 0 {
		g.mu.Lock()
		if g.gen == gen {
			g.plans, g.plansAt = out, time.Now()
		}
		g.mu.Unlock()
	}
	return out, nil
}

// WithTenants: Store untuk SATU permintaan yang hanya membaca. Baris toko yang diberikan (baru saja dibaca saat
// memeriksa login) dipakai lagi oleh Tenant/CompanyOf, jadi tidak ditanyakan berulang ke database. Jangan dipakai untuk
// aksi yang mengubah data, dan jangan disimpan melewati permintaan.
func (s *Store) WithTenants(list ...*Tenant) *Store {
	c := *s
	c.tenants = map[string]*Tenant{}
	for _, t := range list {
		if t != nil {
			c.tenants[t.ID] = t
		}
	}
	return &c
}

// Par menjalankan fungsi-fungsi yang tidak saling bergantung secara bersamaan dan menunggu semuanya selesai.
// Paling banyak parLimit sekaligus, supaya satu halaman tidak memakai seluruh koneksi database.
const parLimit = 4

func Par(fns ...func()) {
	if len(fns) == 1 {
		fns[0]()
		return
	}
	var wg sync.WaitGroup
	var once sync.Once
	var crash any
	slot := make(chan struct{}, parLimit)
	for _, fn := range fns {
		wg.Add(1)
		slot <- struct{}{}
		go func() {
			defer func() {
				if r := recover(); r != nil {
					once.Do(func() { crash = fmt.Sprintf("%v\n%s", r, debug.Stack()) })
				}
				<-slot
				wg.Done()
			}()
			fn()
		}()
	}
	wg.Wait()
	// Panic diteruskan ke pemanggil supaya ditangkap gin.Recovery, bukan mematikan server.
	if crash != nil {
		panic(crash)
	}
}

// ---------- Sesi login ----------

// Session: hasil pemeriksaan login dalam satu query.
type Session struct {
	User            *CurrentUser
	Hash            string // hash password, untuk mencocokkan versi password
	Revoked         bool   // sesi browser sudah dicabut (keluar)
	Tenant, Company *Tenant
}

func aliasCols(cols, alias string) string {
	parts := strings.Split(cols, ",")
	for i, p := range parts {
		parts[i] = alias + "." + strings.TrimSpace(p)
	}
	return strings.Join(parts, ", ")
}

// noLogo: tenantCols tanpa isi logo struk; yang dibaca hanya ada atau tidaknya.
func noLogo(alias string) string {
	return strings.Replace(aliasCols(tenantCols, alias), alias+".receipt_logo", "CASE WHEN "+alias+".receipt_logo <> '' THEN '' ELSE NULL END", 1)
}

// LogoOf: isi logo struk toko (kolom receipt_logo); dibaca dari database bila t berasal dari LoadSession.
func (s *Store) LogoOf(t *Tenant) *string {
	if !t.logoPending {
		return t.ReceiptLogo
	}
	var v sql.NullString
	if s.DB.QueryRow(`SELECT receipt_logo FROM tenants WHERE id = ?`, t.ID).Scan(&v) != nil || !v.Valid {
		return nil
	}
	return &v.String
}

// sessionSelect: pengguna, keanggotaan, toko, perusahaan, pencabutan sesi, dan urutan kuota pengguna sekaligus.
// Aturannya sama dengan LoadActiveUser versi bertahap: toko asal memakai peran di users, toko lain hanya lewat
// keanggotaan aktif; perusahaan = toko induk, atau toko itu sendiri bila tidak punya induk.
var sessionSelect = `SELECT u.id, u.tenant_id, u.name, u.email, u.role, u.active, u.password_hash, m.role,
	(SELECT count(*) FROM revoked_sessions rs WHERE rs.jti = ?),
	(SELECT count(*) FROM users x WHERE x.tenant_id = t.id AND x.active = 1 AND x.role <> 'OWNER'
		AND (x.created_at < u.created_at OR (x.created_at = u.created_at AND x.id < u.id))),
	(SELECT count(*) FROM users x WHERE x.tenant_id = t.id AND x.active = 1 AND x.role = 'OWNER'),
	` + noLogo("t") + `, ` + noLogo("c") + `
	FROM users u
	JOIN tenants t ON t.id = ?
	JOIN tenants c ON c.id = coalesce((SELECT p.id FROM tenants p WHERE p.id = t.parent_tenant_id), t.id)
	LEFT JOIN memberships m ON m.user_id = u.id AND m.tenant_id = t.id AND m.active = 1
	WHERE u.id = ?`

// LoadSession memuat pengguna, toko, dan perusahaannya, dan memastikan akun aktif dan toko tidak ditangguhkan.
// jti kosong = tanpa pemeriksaan pencabutan (token aplikasi). Hasil nil = tidak boleh masuk.
func (s *Store) LoadSession(userID, tenantID, jti string, now time.Time) (*Session, error) {
	return s.loadSession(now, sessionSelect, jti, tenantID, userID)
}

// tokenSessionSelect: sama, untuk pemilik token aplikasi HP (hash token), tanpa pemeriksaan pencabutan sesi browser.
var tokenSessionSelect = strings.NewReplacer(
	"rs.jti = ?", "rs.jti = ''",
	"t.id = ?", "t.id = (SELECT tenant_id FROM api_tokens WHERE token_hash = ?)",
	"u.id = ?", "u.id = (SELECT user_id FROM api_tokens WHERE token_hash = ?)",
).Replace(sessionSelect)

// LoadTokenSession: seperti LoadSession untuk token aplikasi. Masa berlaku dan pencabutan token diperiksa pemanggil.
func (s *Store) LoadTokenSession(tokenHash string, now time.Time) (*Session, error) {
	return s.loadSession(now, tokenSessionSelect, tokenHash, tokenHash)
}

func (s *Store) loadSession(now time.Time, query string, args ...any) (*Session, error) {
	var userID, home, name, email, role, hash string
	var active bool
	var member sql.NullString
	var revoked, before, owners int
	t, err := scanTenants(s.DB.QueryRow(query, args...), 2,
		&userID, &home, &name, &email, &role, &active, &hash, &member, &revoked, &before, &owners)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	tenant, company := t[0], t[1]
	for _, x := range t {
		x.logoPending, x.ReceiptLogo = x.ReceiptLogo != nil, nil
	}
	if !active || tenant.Status != "active" {
		return nil, nil
	}
	if home != tenant.ID {
		if !member.Valid {
			return nil, nil
		}
		role = member.String
	}
	if company.ID == tenant.ID {
		company = tenant
	}
	ent := s.EntitlementOf(company, now)
	f := MaskFeatures(ParseFeatures(tenant.FeatureSettings, tenant.BusinessType), ent)
	u := &CurrentUser{
		ID: userID, TenantID: tenant.ID, Name: name, Email: email, Role: role, TenantName: tenant.Name, TaxRate: tenant.TaxRate,
		ServiceRate: tenant.ServiceRate, ServiceLabel: tenant.ServiceName(),
		Plan: CompanyPlan(company, now), PlanCode: ent.Code, PlanName: ent.Name, BusinessType: tenant.BusinessType, Features: &f,
		Pos: ParsePosSettings(tenant.PosSettings),
	}
	// Kuota pengguna per toko: Owner selalu boleh, lalu pengguna aktif lain menurut urutan dibuat. Anggota dari toko
	// lain tidak memakai kuota toko ini.
	if role != "SUPERADMIN" && role != "OWNER" && home == tenant.ID && ent.MaxUsers >= 0 {
		u.Locked = before >= ent.MaxUsers-min(owners, 1)
	}
	return &Session{User: u, Hash: hash, Revoked: revoked > 0, Tenant: tenant, Company: company}, nil
}
