package core

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Pengaturan kasir per toko/cabang (kolom tenants.pos_settings, JSON).
//
//   - CashRounding: pembulatan total untuk pembayaran TUNAI, selalu ke bawah (toko yang menanggung selisih):
//     0 = tidak dibulatkan, 100 atau 500 = ke bawah ke kelipatan itu. QRIS/transfer/kartu/tempo tidak dibulatkan.
//   - AllowNegativeStock: kasir tetap bisa menjual walau stok kurang (stok menjadi minus). Barang dengan batch
//     kedaluwarsa (apotek) tetap tidak boleh minus.
//   - PinVoid / PinDiscount: kasir boleh membatalkan/retur transaksi, atau memberi diskon di atas batas kasir,
//     bila Owner/Admin/Manager memasukkan PIN supervisor di perangkat kasir.
//   - PinRemoveItem: menghapus atau mengurangi barang di keranjang kasir perlu PIN supervisor.
//   - Poin pelanggan: PointsOff mematikan poin; pelanggan dapat 1 poin setiap PointEarnEvery rupiah belanja;
//     1 poin bernilai PointValue rupiah saat ditukar; PointMinRedeem = minimal poin sekali tukar (0 = bebas).
type PosSettings struct {
	CashRounding       int  `json:"cashRounding"`
	AllowNegativeStock bool `json:"allowNegativeStock"`
	PinVoid            bool `json:"pinVoid"`
	PinDiscount        bool `json:"pinDiscount"`
	PinRemoveItem      bool `json:"pinRemoveItem"`
	PointsOff          bool `json:"pointsOff"`
	PointEarnEvery     int  `json:"pointEarnEvery"`
	PointValue         int  `json:"pointValue"`
	PointMinRedeem     int  `json:"pointMinRedeem"`
	// Batas diskon kasir tanpa persetujuan supervisor (persen dari subtotal setelah promo). nil = bawaan 10%.
	CashierMaxDiscount *int `json:"cashierMaxDiscount"`
	// OrderSources: asal pesanan yang tampil di kasir (lihat core.OrderSources). Kosong = baris "Pesanan dari" tidak tampil.
	OrderSources []string `json:"orderSources"`
}

// CashierMax: batas diskon kasir (0–100%) tanpa persetujuan supervisor.
func (p PosSettings) CashierMax() int {
	if p.CashierMaxDiscount == nil || *p.CashierMaxDiscount < 0 || *p.CashierMaxDiscount > 100 {
		return CashierMaxDiscountPercent
	}
	return *p.CashierMaxDiscount
}

// Batas pengaturan poin.
const (
	DefaultPointEarnEvery = 10_000 // 1 poin per Rp10.000 belanja
	DefaultPointValue     = 100    // 1 poin = Rp100
	MinPointEarnEvery     = 1_000
	MaxPointEarnEvery     = 10_000_000
	MaxPointValue         = 1_000_000
	MaxPointMinRedeem     = 1_000_000
)

func DefaultPosSettings() PosSettings {
	m := CashierMaxDiscountPercent
	return PosSettings{PinVoid: true, PinDiscount: true, PointEarnEvery: DefaultPointEarnEvery, PointValue: DefaultPointValue, CashierMaxDiscount: &m, OrderSources: []string{}}
}

var CashRoundingSteps = []int{0, 100, 500}

func ParsePosSettings(raw *string) PosSettings {
	p := DefaultPosSettings()
	if raw != nil && *raw != "" {
		_ = json.Unmarshal([]byte(*raw), &p)
	}
	if !containsInt(CashRoundingSteps, p.CashRounding) {
		p.CashRounding = 0
	}
	if p.PointEarnEvery < MinPointEarnEvery || p.PointEarnEvery > MaxPointEarnEvery {
		p.PointEarnEvery = DefaultPointEarnEvery
	}
	if p.PointValue < 1 || p.PointValue > MaxPointValue {
		p.PointValue = DefaultPointValue
	}
	if p.PointMinRedeem < 0 || p.PointMinRedeem > MaxPointMinRedeem {
		p.PointMinRedeem = 0
	}
	m := p.CashierMax()
	p.CashierMaxDiscount = &m
	p.OrderSources = knownSources(p.OrderSources)
	return p
}

// knownSources: hanya asal pesanan yang dikenal, tanpa ganda, dengan urutan tetap.
func knownSources(list []string) []string {
	out := []string{}
	for _, v := range OrderSources {
		if contains(list, v) {
			out = append(out, v)
		}
	}
	return out
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Store) PosSettingsOf(tenantID string) PosSettings {
	var raw sql.NullString
	_ = s.DB.QueryRow(`SELECT pos_settings FROM tenants WHERE id = ?`, tenantID).Scan(&raw)
	if !raw.Valid {
		return DefaultPosSettings()
	}
	return ParsePosSettings(&raw.String)
}

// SavePosSettings: hanya kolom yang dikirim yang diubah (aplikasi lama tidak mengirimnya).
func (s *Store) SavePosSettings(tenantID string, f interface {
	Get(string) (string, bool)
}) (bool, error) {
	cur := s.PosSettingsOf(tenantID)
	changed := false
	if v, has := f.Get("cashRounding"); has {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || !containsInt(CashRoundingSteps, n) {
			return false, BusinessError("Pembulatan tunai harus 0, 100, atau 500")
		}
		cur.CashRounding, changed = n, true
	}
	ints := []struct {
		key      string
		dst      *int
		min, max int
		msg      string
	}{
		{"pointEarnEvery", &cur.PointEarnEvery, MinPointEarnEvery, MaxPointEarnEvery, "Belanja per 1 poin harus Rp1.000 sampai Rp10.000.000"},
		{"pointValue", &cur.PointValue, 1, MaxPointValue, "Nilai 1 poin harus Rp1 sampai Rp1.000.000"},
		{"pointMinRedeem", &cur.PointMinRedeem, 0, MaxPointMinRedeem, "Minimal tukar poin harus 0 sampai 1.000.000"},
		{"cashierMaxDiscount", cur.CashierMaxDiscount, 0, 100, "Batas diskon kasir harus 0 sampai 100%"},
	}
	for _, it := range ints {
		if v, has := f.Get(it.key); has {
			n, err := strconv.Atoi(strings.NewReplacer(".", "", ",", "", " ", "").Replace(v))
			if err != nil || n < it.min || n > it.max {
				return false, BusinessError(it.msg)
			}
			*it.dst, changed = n, true
		}
	}
	if v, has := f.Get("orderSources"); has {
		cur.OrderSources, changed = knownSources(strings.Split(v, ",")), true
	}
	if v, has := f.Get("pointsEnabled"); has {
		cur.PointsOff, changed = !(v == "on" || v == "true" || v == "1"), true
	}
	for key, dst := range map[string]*bool{"allowNegativeStock": &cur.AllowNegativeStock, "pinVoid": &cur.PinVoid, "pinDiscount": &cur.PinDiscount, "pinRemoveItem": &cur.PinRemoveItem} {
		if v, has := f.Get(key); has {
			*dst, changed = v == "on" || v == "true" || v == "1", true
		}
	}
	if !changed {
		return false, nil
	}
	b, _ := json.Marshal(cur)
	_, err := s.DB.Exec(`UPDATE tenants SET pos_settings = ? WHERE id = ?`, string(b), tenantID)
	return true, err
}

// CashRoundingOf: potongan pembulatan (rupiah, >= 0) untuk total tunai.
func CashRoundingOf(total float64, step int) float64 {
	if step <= 0 || total <= 0 {
		return 0
	}
	t := int64(total)
	return float64(t % int64(step))
}

// ---------- PIN ----------
//
// PIN per pengguna. Disimpan sebagai PBKDF2-HMAC-SHA256 "pbkdf2$<iterasi>$<salt b64>$<hash b64>".
//
//   - Kasir dan staf gudang: PIN untuk masuk cepat lewat "Ganti kasir". Hash-nya tidak pernah keluar dari server.
//   - Owner, Admin, Manager: PIN hanya untuk menyetujui tindakan kasir, TIDAK bisa dipakai masuk (masuk memakai
//     password). Hash-nya dikirim ke aplikasi kasir untuk pemeriksaan offline (lihat DeviceProfile), jadi jangan
//     pernah menjadikannya cara masuk.
//
// PIN baru wajib 6 angka; PIN lama 4–5 angka tetap diterima sampai diganti.

const (
	pinIterations   = 12000
	NewPinLength    = 6
	PinMaxFailed    = 5
	PinLockDuration = 15 * time.Minute
)

func ValidPin(pin string) bool {
	if len(pin) < 4 || len(pin) > 6 {
		return false
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hashLen := prf.Size()
	blocks := (keyLen + hashLen - 1) / hashLen
	out := make([]byte, 0, blocks*hashLen)
	buf := make([]byte, 4)
	for b := 1; b <= blocks; b++ {
		prf.Reset()
		prf.Write(salt)
		buf[0], buf[1], buf[2], buf[3] = byte(b>>24), byte(b>>16), byte(b>>8), byte(b)
		prf.Write(buf)
		u := prf.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < iter; i++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

func HashPin(pin string) string {
	salt := make([]byte, 12)
	_, _ = rand.Read(salt)
	return pinHashWith(pin, salt, pinIterations)
}

func pinHashWith(pin string, salt []byte, iter int) string {
	h := pbkdf2SHA256([]byte(pin), salt, iter, 32)
	return "pbkdf2$" + strconv.Itoa(iter) + "$" + base64.StdEncoding.EncodeToString(salt) + "$" + base64.StdEncoding.EncodeToString(h)
}

func CheckPin(hash, pin string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" || !ValidPin(pin) {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1000 || iter > 1_000_000 {
		return false
	}
	salt, err1 := base64.StdEncoding.DecodeString(parts[2])
	want, err2 := base64.StdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got := pbkdf2SHA256([]byte(pin), salt, iter, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// SetMyPin: pengguna mengatur atau menghapus PIN sendiri; password akun wajib untuk konfirmasi.
func (s *Store) SetMyPin(u *CurrentUser, password, pin string) error {
	var hash string
	if err := s.DB.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, u.ID).Scan(&hash); err != nil {
		return BusinessError("Akun tidak ditemukan")
	}
	if !CheckPassword(hash, password) {
		return BusinessError("Password salah")
	}
	pin = strings.TrimSpace(pin)
	if pin == "" {
		_, err := s.DB.Exec(`UPDATE users SET pin_hash = NULL, pin_failed = 0, pin_locked_until = NULL WHERE id = ?`, u.ID)
		return err
	}
	if !ValidPin(pin) || len(pin) != NewPinLength {
		return BusinessError("PIN harus 6 angka")
	}
	if weakPin(pin) {
		return BusinessError("PIN terlalu mudah ditebak (mis. 123456 atau 000000). Pilih angka lain.")
	}
	_, err := s.DB.Exec(`UPDATE users SET pin_hash = ?, pin_failed = 0, pin_locked_until = NULL WHERE id = ?`, HashPin(pin), u.ID)
	return err
}

func weakPin(p string) bool {
	same, up, down := true, true, true
	for i := 1; i < len(p); i++ {
		same = same && p[i] == p[0]
		up = up && p[i] == p[i-1]+1
		down = down && p[i]+1 == p[i-1]
	}
	return same || up || down
}

func (s *Store) HasPin(userID string) bool {
	var h sql.NullString
	return s.DB.QueryRow(`SELECT pin_hash FROM users WHERE id = ?`, userID).Scan(&h) == nil && h.Valid && h.String != ""
}

// VerifyUserPin: periksa PIN satu pengguna dengan batas salah 5 kali (dikunci 15 menit).
func (s *Store) VerifyUserPin(userID, pin string) error {
	var h sql.NullString
	var failed int
	var locked sql.NullInt64
	if err := s.DB.QueryRow(`SELECT pin_hash, pin_failed, pin_locked_until FROM users WHERE id = ? AND active = 1`, userID).Scan(&h, &failed, &locked); err != nil {
		return BusinessError("Pengguna tidak ditemukan")
	}
	now := Now()
	if locked.Valid && locked.Int64 > now.Unix() {
		return BusinessError("PIN dikunci karena salah " + itoa(PinMaxFailed) + " kali. Coba lagi setelah " + itoa(int((time.Unix(locked.Int64, 0).Sub(now)).Minutes())+1) + " menit, atau masuk dengan password.")
	}
	if !h.Valid || h.String == "" {
		return BusinessError("Pengguna ini belum mengatur PIN")
	}
	if !CheckPin(h.String, pin) {
		failed++
		var lockAt any
		if failed >= PinMaxFailed {
			lockAt, failed = now.Add(PinLockDuration).Unix(), 0
		}
		_, _ = s.DB.Exec(`UPDATE users SET pin_failed = ?, pin_locked_until = ? WHERE id = ?`, failed, lockAt, userID)
		return BusinessError("PIN salah")
	}
	// Hanya menulis bila perlu. Pemeriksaan ini juga jalan di dalam transaksi kasir: di SQLite, menulis lewat koneksi
	// lain di saat itu menunggu kunci sampai 10 detik.
	if failed > 0 || locked.Valid {
		_, _ = s.DB.Exec(`UPDATE users SET pin_failed = 0, pin_locked_until = NULL WHERE id = ?`, userID)
	}
	return nil
}

// tenantMembersSQL: pengguna toko ini beserta perannya (toko asal di users, toko lain lewat keanggotaan aktif).
// Dua parameter: tenantID, tenantID.
const tenantMembersSQL = `SELECT id AS uid, role FROM users WHERE tenant_id = ? UNION ALL SELECT user_id AS uid, role FROM memberships WHERE tenant_id = ? AND active = 1`

// Supervisor: Owner/Admin/Manager toko ini yang sudah mengatur PIN (pilihan di layar persetujuan).
type Supervisor struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	PinHash string `json:"pinHash,omitempty"`
}

var SupervisorRoles = []string{"OWNER", "ADMIN", "MANAGER"}

// Supervisors: withHash hanya untuk DeviceProfile (pemeriksaan offline di aplikasi kasir); web memeriksa ke server.
func (s *Store) Supervisors(tenantID string, withHash bool) []Supervisor {
	out := []Supervisor{}
	rows, err := s.DB.Query(`SELECT u.id, u.name, r.role, u.pin_hash FROM (`+tenantMembersSQL+`) r JOIN users u ON u.id = r.uid
		WHERE r.role IN ('OWNER','ADMIN','MANAGER') AND u.active = 1 AND u.pin_hash IS NOT NULL AND u.pin_hash != '' ORDER BY u.name`, tenantID, tenantID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var sv Supervisor
		if rows.Scan(&sv.ID, &sv.Name, &sv.Role, &sv.PinHash) == nil {
			if !withHash {
				sv.PinHash = ""
			}
			out = append(out, sv)
		}
	}
	return out
}

// Approval: persetujuan supervisor yang dikirim bersama aksi kasir. Online: PIN diperiksa server.
// Offline (aplikasi HP): PIN hanya diperiksa di HP; server memastikan pemberi persetujuan sah, tapi tidak bisa
// memastikan PIN-nya. Karena itu setiap persetujuan offline dicatat sebagai AuditOfflineApproval untuk ditinjau Owner.
type Approval struct {
	By      string `json:"by"`
	Pin     string `json:"pin,omitempty"`
	Offline bool   `json:"offline,omitempty"`
}

// AuditOfflineApproval: persetujuan supervisor yang belum bisa dipastikan server (lihat OfflineApprovals).
const AuditOfflineApproval = "OFFLINE_APPROVAL"

// OfflineApprovals: jumlah persetujuan offline sejak waktu tertentu, untuk "Perlu perhatian" di dashboard.
func (s *Store) OfflineApprovals(tenantID string, since time.Time) int {
	var n int
	_ = s.DB.QueryRow(`SELECT count(*) FROM audit_logs WHERE tenant_id = ? AND action = ? AND created_at >= ?`, tenantID, AuditOfflineApproval, since.Unix()).Scan(&n)
	return n
}

// CheckApproval: kembalikan nama supervisor bila sah.
func (s *Store) CheckApproval(tenantID string, a *Approval, offlineSale bool) (string, error) {
	if a == nil || a.By == "" {
		return "", BusinessError("Perlu PIN supervisor")
	}
	var name string
	if err := s.DB.QueryRow(`SELECT u.name FROM (`+tenantMembersSQL+`) r JOIN users u ON u.id = r.uid WHERE u.id = ? AND r.role IN ('OWNER','ADMIN','MANAGER') AND u.active = 1`,
		tenantID, tenantID, a.By).Scan(&name); err != nil {
		return "", BusinessError("Supervisor tidak valid")
	}
	if a.Offline && offlineSale {
		if !s.HasPin(a.By) {
			return "", BusinessError("Supervisor belum mengatur PIN")
		}
		return name, nil
	}
	if err := s.VerifyUserPin(a.By, a.Pin); err != nil {
		return "", err
	}
	return name, nil
}

// IsSupervisorAnywhere: Owner/Admin/Manager di toko mana pun. PIN-nya tidak boleh dipakai masuk, termasuk di toko
// tempat ia hanya kasir, karena sesudah masuk ia bisa pindah ke toko lain dengan peran yang lebih tinggi.
func (s *Store) IsSupervisorAnywhere(userID string) bool {
	var n int
	err := s.DB.QueryRow(`SELECT count(*) FROM (SELECT id AS uid, role FROM users UNION ALL SELECT user_id AS uid, role FROM memberships WHERE active = 1) r
		WHERE r.uid = ? AND r.role IN ('OWNER','ADMIN','MANAGER','SUPERADMIN')`, userID).Scan(&n)
	return err != nil || n > 0
}

// PinUser: pengguna toko yang bisa masuk dengan PIN (ganti kasir): kasir dan staf gudang saja.
type PinUser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

func (s *Store) PinUsers(tenantID string) []PinUser {
	out := []PinUser{}
	rows, err := s.DB.Query(`SELECT u.id, u.name, r.role FROM (`+tenantMembersSQL+`) r JOIN users u ON u.id = r.uid
		WHERE u.active = 1 AND r.role IN ('CASHIER','WAREHOUSE') AND u.role IN ('CASHIER','WAREHOUSE') AND u.pin_hash IS NOT NULL AND u.pin_hash != ''
			AND NOT EXISTS (SELECT 1 FROM memberships m WHERE m.user_id = u.id AND m.active = 1 AND m.role NOT IN ('CASHIER','WAREHOUSE'))
		ORDER BY u.name`, tenantID, tenantID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p PinUser
		if rows.Scan(&p.ID, &p.Name, &p.Role) == nil {
			out = append(out, p)
		}
	}
	return out
}
