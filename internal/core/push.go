package core

import (
	"database/sql"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Push notifikasi ke HP (Firebase Cloud Messaging, aplikasi kasir) dan ke browser (Web Push, halaman Super Admin).
// Notifikasi hanya berisi judul + kalimat singkat; isi lengkap tetap dibuka di aplikasi/web dengan izin peran yang
// berlaku. Penerima dipilih per izin peran, dan tiap perangkat bisa mematikan jenis tertentu.
//
// Pengaturan (.env, diisi pemilik server):
//   FCM_SERVICE_ACCOUNT_FILE  path file JSON akun layanan Firebase (atau FCM_SERVICE_ACCOUNT_JSON berisi JSON-nya)
//   FIREBASE_API_KEY, FIREBASE_APP_ID, FIREBASE_SENDER_ID  konfigurasi aplikasi Android dari konsol Firebase
//   VAPID_PUBLIC_KEY, VAPID_PRIVATE_KEY  kunci Web Push (buat dengan `./pos vapid-keys`), VAPID_SUBJECT opsional

// Jenis notifikasi.
const (
	TopicQueue   = "queue"
	TopicPayment = "payment"
	TopicInfo    = "info"
	TopicStock   = "stock"
	// Khusus Super Admin.
	TopicSignup       = "signup"
	TopicSubscription = "subscription"
	TopicWeekly       = "weekly"
	TopicAdmin        = "admin"
)

type PushTopic struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Desc  string `json:"desc"`
	perms []string
}

var tenantTopics = []PushTopic{
	{TopicQueue, "Antrean", "Pelanggan mengambil nomor antrean online.", []string{PermPosUse}},
	{TopicPayment, "Pembayaran & saldo", "Langganan dan isi saldo lunas, penarikan diproses, hasil topup, saldo topup menipis.", []string{PermSettingsManage}},
	{TopicInfo, "Info toko", "Ringkasan penjualan harian, pengingat langganan, pengumuman.", []string{PermSettingsManage, PermDashboardView}},
	{TopicStock, "Stok menipis", "Produk atau bahan baku mencapai stok minimum.", []string{PermStockManage}},
}

var adminTopics = []PushTopic{
	{TopicSignup, "Pengguna baru", "Ada usaha baru yang mendaftar.", nil},
	{TopicSubscription, "Langganan", "Tagihan langganan lunas.", nil},
	{TopicWeekly, "Rekap mingguan", "Ringkasan platform setiap Senin pagi.", nil},
	{TopicAdmin, "Operasional", "Penarikan saldo, saldo VIP-Reseller, transaksi topup yang perlu dicek.", nil},
}

// PushTopicsFor: jenis notifikasi yang boleh diterima peran ini.
func PushTopicsFor(role string) []PushTopic {
	if role == "SUPERADMIN" {
		return adminTopics
	}
	var out []PushTopic
	for _, t := range tenantTopics {
		for _, p := range t.perms {
			if Can(role, p) {
				out = append(out, t)
				break
			}
		}
	}
	return out
}

// PushMsg: satu notifikasi. Perm membatasi penerima (kosong = izin bawaan jenisnya).
type PushMsg struct {
	Topic  string
	Title  string
	Body   string
	Screen string // layar yang dibuka saat notifikasi disentuh (aplikasi) atau alamat (web)
	Tag    string // notifikasi dengan tag sama saling menggantikan
	Perm   string
}

type pushTarget struct {
	ID, Kind, Token string
	Keys            *string
}

// ---------- Perangkat ----------

// RegisterPushDevice: simpan/ganti token perangkat. Token yang sama berpindah ke pengguna yang sedang login.
func (s *Store) RegisterPushDevice(u *CurrentUser, apiTokenID *string, kind, token string, keys *string, deviceName *string, muted []string) error {
	if kind != "FCM" && kind != "WEB" {
		return BusinessError("Jenis perangkat tidak dikenal.")
	}
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 4096 {
		return BusinessError("Token notifikasi tidak valid.")
	}
	now := Now().Unix()
	_, err := s.DB.Exec(`INSERT INTO push_devices (id, user_id, tenant_id, api_token_id, kind, token, keys, muted, device_name, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(token) DO UPDATE SET user_id = excluded.user_id, tenant_id = excluded.tenant_id, api_token_id = excluded.api_token_id,
			kind = excluded.kind, keys = excluded.keys, muted = excluded.muted, device_name = excluded.device_name, last_error = NULL, updated_at = excluded.updated_at`,
		NewUUID(), u.ID, u.TenantID, apiTokenID, kind, token, keys, cleanMuted(u.Role, muted), deviceName, now, now)
	return err
}

func cleanMuted(role string, muted []string) string {
	var out []string
	for _, t := range PushTopicsFor(role) {
		for _, m := range muted {
			if m == t.Key {
				out = append(out, t.Key)
			}
		}
	}
	return strings.Join(out, ",")
}

// SetPushMuted: ubah jenis yang dimatikan untuk perangkat milik pengguna ini.
func (s *Store) SetPushMuted(u *CurrentUser, token string, muted []string) bool {
	r, err := s.DB.Exec(`UPDATE push_devices SET muted = ?, updated_at = ? WHERE token = ? AND user_id = ?`, cleanMuted(u.Role, muted), Now().Unix(), token, u.ID)
	if err != nil {
		return false
	}
	n, _ := r.RowsAffected()
	return n == 1
}

// UnregisterPushDevice: hapus token milik pengguna ini (logout, atau notifikasi dimatikan).
func (s *Store) UnregisterPushDevice(userID, token string) {
	_, _ = s.DB.Exec(`DELETE FROM push_devices WHERE token = ? AND user_id = ?`, token, userID)
}

// UnregisterPushForAPIToken: token aplikasi dicabut → perangkatnya tidak menerima notifikasi lagi.
func (s *Store) UnregisterPushForAPIToken(apiTokenID string) {
	_, _ = s.DB.Exec(`DELETE FROM push_devices WHERE api_token_id = ?`, apiTokenID)
}

// PushDevice: status notifikasi satu perangkat milik pengguna.
func (s *Store) PushDevice(userID, token string) (muted []string, ok bool) {
	var m string
	if s.DB.QueryRow(`SELECT muted FROM push_devices WHERE token = ? AND user_id = ?`, token, userID).Scan(&m) != nil {
		return nil, false
	}
	if m == "" {
		return []string{}, true
	}
	return strings.Split(m, ","), true
}

// ---------- Penerima ----------

func topicPerms(topic string) []string {
	for _, t := range tenantTopics {
		if t.Key == topic {
			return t.perms
		}
	}
	return nil
}

// targets: perangkat yang masih sah (pengguna aktif, token aplikasi belum dicabut/kedaluwarsa, password belum
// diganti), peran berhak, dan jenis ini tidak dimatikan.
func (s *Store) targets(where string, args []any, topic string, allow func(role string) bool) []pushTarget {
	rows, err := s.DB.Query(`SELECT d.id, d.kind, d.token, d.keys, d.muted, u.role, u.password_hash, d.api_token_id, t.revoked_at, t.expires_at, t.password_version
		FROM push_devices d JOIN users u ON u.id = d.user_id LEFT JOIN api_tokens t ON t.id = d.api_token_id
		WHERE u.active = 1 AND `+where, args...)
	if err != nil {
		slog.Error("[push] penerima gagal dibaca", "err", err)
		return nil
	}
	defer rows.Close()
	now := Now().Unix()
	var out []pushTarget
	for rows.Next() {
		var d pushTarget
		var muted, role, hash string
		var apiTok, pv sql.NullString
		var revoked, expires sql.NullInt64
		if rows.Scan(&d.ID, &d.Kind, &d.Token, &d.Keys, &muted, &role, &hash, &apiTok, &revoked, &expires, &pv) != nil {
			continue
		}
		if apiTok.Valid {
			if revoked.Valid || !expires.Valid || expires.Int64 <= now || (pv.Valid && pv.String != "" && pv.String != PasswordVersion(hash)) {
				continue
			}
		} else if d.Kind == "FCM" {
			continue // token aplikasi sudah dihapus
		}
		if !allow(role) || (topic != "" && containsStr(strings.Split(muted, ","), topic)) {
			continue
		}
		out = append(out, d)
	}
	return out
}

func containsStr(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// PushTenant: kirim ke pengguna usaha ini yang berhak. Untuk cabang, Owner/Admin usaha induk ikut menerima.
func (s *Store) PushTenant(tenantID string, m PushMsg) {
	if !PushConfigured() || tenantID == "" {
		return
	}
	perms := topicPerms(m.Topic)
	if m.Perm != "" {
		perms = []string{m.Perm}
	}
	var parent sql.NullString
	_ = s.DB.QueryRow(`SELECT parent_tenant_id FROM tenants WHERE id = ?`, tenantID).Scan(&parent)
	// Usaha perangkat mengikuti token aplikasi (berubah saat pengguna pindah cabang di aplikasi).
	where, args := `coalesce(t.tenant_id, d.tenant_id) = ? AND u.role <> 'SUPERADMIN'`, []any{tenantID}
	if parent.Valid && parent.String != "" {
		where = `(coalesce(t.tenant_id, d.tenant_id) = ? OR (coalesce(t.tenant_id, d.tenant_id) = ? AND u.role IN ('OWNER','ADMIN'))) AND u.role <> 'SUPERADMIN'`
		args = []any{tenantID, parent.String}
	}
	list := s.targets(where, args, m.Topic, func(role string) bool {
		for _, p := range perms {
			if Can(role, p) {
				return true
			}
		}
		return false
	})
	s.dispatch(list, m)
}

// PushSuperAdmins: kirim ke semua Super Admin (browser yang mengaktifkan notifikasi).
func (s *Store) PushSuperAdmins(m PushMsg) {
	if !PushConfigured() {
		return
	}
	if m.Screen == "" {
		m.Screen = "/admin"
	}
	s.dispatch(s.targets(`u.role = 'SUPERADMIN'`, nil, m.Topic, func(string) bool { return true }), m)
}

// PushToUser: tes dari layar pengaturan notifikasi (hanya perangkat pengguna itu sendiri).
func (s *Store) PushToUser(userID string, m PushMsg) int {
	list := s.targets(`u.id = ?`, []any{userID}, "", func(string) bool { return true })
	s.dispatch(list, m)
	return len(list)
}

// ---------- Pengiriman (antrean di latar, tidak memperlambat transaksi) ----------

type pushJob struct {
	t pushTarget
	m PushMsg
}

var (
	pushOnce  sync.Once
	pushQueue chan pushJob
	// PushSync: kirim langsung (untuk tes).
	PushSync bool
)

func (s *Store) dispatch(list []pushTarget, m PushMsg) {
	if len(list) == 0 {
		return
	}
	m.Title, m.Body = PlainName(m.Title, 80), truncateRunes(m.Body, 240)
	if PushSync {
		for _, t := range list {
			s.sendOne(t, m)
		}
		return
	}
	pushOnce.Do(func() {
		pushQueue = make(chan pushJob, 2000)
		for i := 0; i < 4; i++ {
			go func() {
				for j := range pushQueue {
					s.sendOne(j.t, j.m)
				}
			}()
		}
	})
	for _, t := range list {
		select {
		case pushQueue <- pushJob{t, m}:
		default:
			slog.Warn("[push] antrean penuh, notifikasi dilewati", "title", m.Title)
		}
	}
}

func (s *Store) sendOne(t pushTarget, m PushMsg) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("[push] panic", "err", r)
		}
	}()
	var gone bool
	var err error
	switch t.Kind {
	case "FCM":
		gone, err = sendFCM(t.Token, m)
	case "WEB":
		gone, err = sendWebPush(t, m)
	default:
		return
	}
	switch {
	case gone:
		// Aplikasi dihapus / izin notifikasi dicabut: token tidak berlaku lagi.
		_, _ = s.DB.Exec(`DELETE FROM push_devices WHERE id = ?`, t.ID)
	case err != nil:
		slog.Warn("[push] gagal kirim", "kind", t.Kind, "err", err)
		_, _ = s.DB.Exec(`UPDATE push_devices SET last_error = ? WHERE id = ?`, truncateRunes(err.Error(), 300), t.ID)
	}
}

func truncateRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}

// FCMReady: notifikasi aplikasi HP bisa dipakai.
func FCMReady() bool { return fcmConfigured() }

// PushConfigured: ada minimal satu jalur kirim (FCM atau Web Push).
func PushConfigured() bool { return fcmConfigured() || webPushConfigured() }

// pushOnceRef: tandai ref (mis. "harian:<tenant>:<tanggal>") sudah dikirim. false bila sudah pernah.
func (s *Store) pushOnceRef(ref string) bool {
	r, err := s.DB.Exec(`INSERT INTO push_sent (ref, created_at) VALUES (?, ?) ON CONFLICT(ref) DO NOTHING`, ref, Now().Unix())
	if err != nil {
		return false
	}
	n, _ := r.RowsAffected()
	return n == 1
}

// PrunePushSent: buang catatan lama (dipanggil dari tugas berkala).
func (s *Store) PrunePushSent(now time.Time) {
	_, _ = s.DB.Exec(`DELETE FROM push_sent WHERE created_at < ?`, now.Add(-60*24*time.Hour).Unix())
}
