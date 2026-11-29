package core

import (
	"database/sql"
	"strings"
	"time"
)

// RequestAccountDeletion: permintaan hapus akun dari web (/hapus-akun) atau aplikasi HP (syarat Google Play).
// Pemohon harus sudah masuk dan mengetik ulang password. Owner meminta hapus seluruh usaha beserta datanya;
// peran lain hanya akun penggunanya sendiri. Penghapusan dikerjakan Super Admin setelah dicek
// (sesuai Kebijakan Privasi bagian 9); pemohon dan owner menerima email tanda terima.
func (s *Store) RequestAccountDeletion(u *CurrentUser, password, reason, via string, allow func(string, int, time.Duration) (bool, int)) (string, error) {
	if u.Role == "SUPERADMIN" {
		return "", BusinessError("Akun Super Admin tidak bisa dihapus lewat permintaan ini.")
	}
	if ok, retry := allow("delete-request:"+u.ID, 3, 24*time.Hour); !ok {
		return "", BusinessError(waitMsg(retry))
	}
	var hash, email, name string
	if s.DB.QueryRow(`SELECT password_hash, email, name FROM users WHERE id = ?`, u.ID).Scan(&hash, &email, &name) != nil || !CheckPassword(hash, password) {
		return "", BusinessError("Password salah.")
	}
	reason = PlainName(strings.TrimSpace(reason), 500)
	store := s.pushTenantName(u.TenantID)
	owner := u.Role == "OWNER"
	scope := "akun pengguna " + name + " (" + strings.ToLower(roleLabel(u.Role)) + ") di " + store
	if owner {
		scope = "seluruh usaha " + store + " beserta cabang, pengguna, dan datanya"
	}
	if via != "app" {
		via = "web"
	}
	now := Now()
	_ = s.tx(func(tx *sql.Tx) error {
		uid := u.ID
		return s.audit(tx, u.TenantID, &uid, "ACCOUNT_DELETE_REQUEST", &uid, name+" meminta hapus "+scope+" (lewat "+via+")", now)
	})
	msg := "Pemohon: " + name + " <" + email + ">\nPeran: " + u.Role + "\nUsaha: " + store + " (" + u.TenantID + ")\nYang dihapus: " + scope + "\nLewat: " + via
	if reason != "" {
		msg += "\nAlasan: " + reason
	}
	s.NotifySuperAdmins("Permintaan hapus akun: "+store, msg)

	receipt := "Halo " + name + ",\n\nKami menerima permintaan menghapus " + scope + ".\n" +
		"Tim kami akan memprosesnya paling lambat 7 hari kerja dan mengabari lewat email ini. Salinan cadangan ikut terhapus " +
		"sesuai Kebijakan Privasi. Jika kamu tidak merasa meminta ini, segera balas email ini dan ganti password.\n"
	go SendMail(email, "Permintaan hapus akun diterima", receipt)
	if !owner {
		for _, o := range s.ownersOf(u.TenantID) {
			go SendMail(o.email, "Permintaan hapus akun pengguna", "Halo "+o.name+",\n\n"+name+" ("+email+") meminta akun penggunanya di "+store+" dihapus. Data penjualan usaha tetap tersimpan.\n")
		}
	}
	return "Permintaan terkirim. Kami memprosesnya paling lambat 7 hari kerja dan mengabari lewat email " + email + ".", nil
}
