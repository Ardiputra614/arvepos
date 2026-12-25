package core

import (
	"database/sql"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Tugas langganan (sama dengan lib/subscription-jobs.ts): pengingat trial dan jatuh tempo (H-7, H-3, H-1),
// pemberitahuan turun ke paket Gratis, dan penghapusan usaha Gratis yang belum pernah membayar serta tidak
// aktif InactiveDays hari (diperingatkan InactiveNoticeDays hari sebelumnya). Aman dijalankan berulang.

const inactiveTitle = "Akun tidak aktif akan dihapus"

const trialTodayTitle = "Trial berakhir hari ini"

type JobReport struct {
	Checked int
	Notices int
	Deleted []string
}

type owner struct{ email, name string }

func (s *Store) ownersOf(companyID string) []owner {
	rows, err := s.DB.Query(`SELECT email, name FROM users WHERE tenant_id = ? AND role = 'OWNER' AND active = 1`, companyID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []owner
	for rows.Next() {
		var o owner
		if rows.Scan(&o.email, &o.name) == nil {
			out = append(out, o)
		}
	}
	return out
}

// notify: notifikasi di aplikasi, WA (ref unik, atau "" tanpa WA), dan email ke owner.
func (s *Store) notify(c *Tenant, title, message, wa string, now time.Time) {
	_, _ = s.DB.Exec(`INSERT INTO notifications (id, tenant_id, title, message, sender_id, created_at) VALUES (?, ?, ?, ?, NULL, ?)`,
		NewUUID(), c.ID, title, message, now.Unix())
	// Push hanya kalimat pertama (status): notifikasi tampil di aplikasi versi Play Store juga. Situs pembelian
	// (tanpa tautan) hanya disebut bila Super Admin menyalakan info pembelian untuk aplikasi Play.
	body := firstSentence(message)
	if site := PurchaseSite(); site != "" && s.PlayPurchaseInfo() {
		body += " Pembelian paket melalui " + site + "."
	}
	s.PushTenant(c.ID, PushMsg{Topic: TopicInfo, Title: title, Body: body, Perm: PermSettingsManage, Screen: "settings"})
	if wa != "" {
		s.NotifyOwnerWa(c.ID, c.Phone, title, message, wa)
	}
	link := SubscriptionLink()
	for _, o := range s.ownersOf(c.ID) {
		body := "Halo " + o.name + ",\n\n" + message
		if link != "" {
			body += "\n\nPilih paket dan bayar di " + link + " (masuk dengan akun Owner)."
		}
		SendMail(o.email, title, body+"\n")
	}
}

// SubscriptionLink: tautan pendek ke halaman paket langganan di web (APP_URL/langganan), "" bila APP_URL kosong.
// Hanya dipakai di email/WhatsApp, tidak pernah di aplikasi versi Play Store.
func SubscriptionLink() string {
	appURL := strings.TrimRight(os.Getenv("APP_URL"), "/")
	if appURL == "" {
		return ""
	}
	return appURL + "/langganan"
}

func (s *Store) companyIDs(companyID string) []any {
	ids := []any{companyID}
	rows, err := s.DB.Query(`SELECT id FROM tenants WHERE parent_tenant_id = ?`, companyID)
	if err != nil {
		return ids
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// DeleteCompany: hapus perusahaan beserta semua cabang dan seluruh datanya. Mengembalikan nama usaha.
func (s *Store) DeleteCompany(c *Tenant, reason string) (string, error) {
	ids := s.companyIDs(c.ID)
	var ownerEmail any
	if o := s.ownersOf(c.ID); len(o) > 0 {
		ownerEmail = o[0].email
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	// Pengguna yang berasal dari usaha ini ikut dihapus (keanggotaan mereka di usaha lain ikut terhapus).
	var userIDs []any
	rows, err := tx.Query(`SELECT id FROM users WHERE tenant_id IN (`+placeholders(len(ids))+`)`, ids...)
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			userIDs = append(userIDs, id)
		}
	}
	rows.Close()
	// Anak dulu, lalu induk (data lain ikut terhapus lewat cascade tenant).
	if len(ids) > 1 {
		if _, err := tx.Exec(`DELETE FROM tenants WHERE id IN (`+placeholders(len(ids)-1)+`)`, ids[1:]...); err != nil {
			return "", err
		}
	}
	if _, err := tx.Exec(`DELETE FROM tenants WHERE id = ?`, c.ID); err != nil {
		return "", err
	}
	if len(userIDs) > 0 {
		if _, err := tx.Exec(`DELETE FROM users WHERE id IN (`+placeholders(len(userIDs))+`)`, userIDs...); err != nil {
			return "", err
		}
	}
	if _, err := tx.Exec(`INSERT INTO tenant_deletions (id, tenant_name, owner_email, branch_count, reason, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		NewUUID(), c.Name, ownerEmail, len(ids)-1, reason, Now().Unix()); err != nil {
		return "", err
	}
	return c.Name, tx.Commit()
}

// LastActivityOf: aktivitas terakhir perusahaan (semua cabang): transaksi, perubahan tercatat, aplikasi HP, atau login.
func (s *Store) LastActivityOf(companyID string, fallback time.Time) time.Time {
	ids := s.companyIDs(companyID)
	in := placeholders(len(ids))
	latest := fallback
	for _, q := range []string{
		`SELECT max(created_at) FROM sales WHERE tenant_id IN (` + in + `)`,
		`SELECT max(created_at) FROM audit_logs WHERE tenant_id IN (` + in + `)`,
		`SELECT max(last_used_at) FROM api_tokens WHERE tenant_id IN (` + in + `)`,
	} {
		var v sql.NullInt64
		if s.DB.QueryRow(q, ids...).Scan(&v) == nil && v.Valid {
			if t := time.Unix(v.Int64, 0); t.After(latest) {
				latest = t
			}
		}
	}
	var login sql.NullInt64
	if s.DB.QueryRow(`SELECT last_login_at FROM tenants WHERE id = ?`, companyID).Scan(&login) == nil && login.Valid {
		if t := time.Unix(login.Int64, 0); t.After(latest) {
			latest = t
		}
	}
	return latest
}

func sameTime(a, b *time.Time) bool { return a != nil && b != nil && a.Unix() == b.Unix() }

func (s *Store) RunSubscriptionJobs(now time.Time) JobReport {
	r := JobReport{}
	free := s.FreePlan()
	freeRule := "paket " + free.Name
	if free.MaxSalesPerDay >= 0 {
		freeRule = "paket " + free.Name + " (maks. " + strconv.Itoa(free.MaxSalesPerDay) + " transaksi per hari)"
	}
	rows, err := s.DB.Query(`SELECT `+tenantCols+` FROM tenants WHERE parent_tenant_id IS NULL AND slug != ?`, PlatformSlug)
	if err != nil {
		slog.Error("langganan: baca usaha", "err", err)
		return r
	}
	var companies []*Tenant
	for rows.Next() {
		if t, e := scanTenant(rows); e == nil {
			companies = append(companies, t)
		}
	}
	rows.Close()

	for _, c := range companies {
		a := AccessOf(c, now)
		r.Checked++
		setTrial := func(n int) { _, _ = s.DB.Exec(`UPDATE tenants SET trial_notice_level = ? WHERE id = ?`, n, c.ID) }
		unixOrNil := func(t *time.Time) any {
			if t == nil {
				return nil
			}
			return t.Unix()
		}

		switch a.State {
		case "paid":
			if c.TrialNoticeLevel != 0 {
				setTrial(0)
			}
			// Pengingat jatuh tempo H-7, H-3, H-1. Masa aktif berubah (diperpanjang) = mulai dari awal.
			if c.PlanExpiresAt == nil || s.PlayAutoRenews(c.ID) {
				continue // Google Play memperpanjang otomatis: tidak perlu diingatkan
			}
			level := 0
			if sameTime(c.RenewNoticeFor, c.PlanExpiresAt) {
				level = c.RenewNoticeLevel
			} else {
				_, _ = s.DB.Exec(`UPDATE tenants SET renew_notice_level = 0, renew_notice_for = ? WHERE id = ?`, c.PlanExpiresAt.Unix(), c.ID)
			}
			left := c.PlanExpiresAt.Sub(now)
			target := 0
			switch {
			case left <= day:
				target = 3
			case left <= 3*day:
				target = 2
			case left <= 7*day:
				target = 1
			}
			if target > level {
				days := int(jsCeil(float64(left) / float64(day)))
				if days < 1 {
					days = 1
				}
				when, title := strconv.Itoa(days)+" hari lagi", "Langganan berakhir "+strconv.Itoa(days)+" hari lagi"
				if days <= 1 {
					when, title = "besok", "Langganan berakhir besok"
				}
				msg := "Langganan " + c.Name + " berakhir " + when + ", pada " + FormatDateTime(*c.PlanExpiresAt) +
					". Perpanjang di Pengaturan › Langganan supaya semua fitur tetap aktif. Jika tidak diperpanjang, usaha turun ke " + freeRule + "; data tetap aman."
				if days <= 1 {
					msg += " Pastikan HP kasir tersambung internet hari ini supaya perpanjangan terbaca."
				}
				wa := "" // WA hanya untuk H-3 dan H-1.
				if target >= 2 {
					wa = "renew:" + c.ID + ":" + strconv.FormatInt(c.PlanExpiresAt.UnixMilli(), 10) + ":" + strconv.Itoa(target)
				}
				s.notify(c, title, msg, wa, now)
				_, _ = s.DB.Exec(`UPDATE tenants SET renew_notice_level = ?, renew_notice_for = ? WHERE id = ?`, target, c.PlanExpiresAt.Unix(), c.ID)
				r.Notices++
			}
			continue

		case "trial":
			// H-2 (tidak dikirim bila trial sudah berakhir hari ini juga: cukup pesan hari H).
			if c.TrialNoticeLevel < 1 && a.TrialEndsAt != nil && a.TrialEndsAt.Sub(now) <= 2*day && DayKey(now) != DayKey(*a.TrialEndsAt) {
				s.notify(c, "Trial akan berakhir", "Masa trial "+c.Name+" berakhir "+FormatDateTime(*a.TrialEndsAt)+
					". Pilih paket di Pengaturan › Langganan supaya semua fitur tetap aktif. Jika tidak berlangganan, usaha turun ke "+freeRule+"; data tetap aman.",
					"trial:"+c.ID+":1", now)
				setTrial(1)
				r.Notices++
			}
			// Hari H: trial berakhir hari ini (WIB). Dikirim mulai pukul 08.00, atau lebih awal bila trial habis
			// dalam 2 jam. Sekali per usaha (dicek dari notifikasi yang sudah ada).
			if a.TrialEndsAt != nil && DayKey(now) == DayKey(*a.TrialEndsAt) && a.TrialEndsAt.After(now) &&
				(now.In(WIB).Hour() >= 8 || a.TrialEndsAt.Sub(now) <= 2*time.Hour) {
				var sent int
				_ = s.DB.QueryRow(`SELECT count(*) FROM notifications WHERE tenant_id = ? AND title = ?`, c.ID, trialTodayTitle).Scan(&sent)
				if sent == 0 {
					s.notify(c, trialTodayTitle, "Masa trial "+c.Name+" berakhir hari ini pukul "+FormatTime(*a.TrialEndsAt)+
						" WIB. Pilih paket supaya semua fitur tetap aktif. Jika tidak berlangganan, usaha turun ke "+freeRule+"; data tetap aman.",
						"trial:"+c.ID+":hari-h", now)
					r.Notices++
				}
			}
			continue
		}

		// Gratis (trial atau langganan sudah berakhir).
		if a.EverPaid {
			// Pernah membayar: tidak pernah dihapus otomatis.
			if c.RenewNoticeLevel < 4 {
				var ms int64
				if c.PlanExpiresAt != nil {
					ms = c.PlanExpiresAt.UnixMilli()
				}
				s.notify(c, "Langganan berakhir, turun ke paket "+free.Name, "Langganan "+c.Name+" sudah berakhir, jadi usaha sekarang memakai "+freeRule+
					". Semua data tetap aman dan fitur berbayar aktif lagi begitu langganan diperpanjang.", "renew:"+c.ID+":"+strconv.FormatInt(ms, 10)+":4", now)
				_, _ = s.DB.Exec(`UPDATE tenants SET renew_notice_level = 4, renew_notice_for = ? WHERE id = ?`, unixOrNil(c.PlanExpiresAt), c.ID)
				r.Notices++
			}
			continue
		}
		if c.TrialNoticeLevel < 2 {
			s.notify(c, "Trial berakhir, sekarang paket "+free.Name, "Masa trial "+c.Name+" sudah berakhir. Kasir tetap bisa dipakai dengan "+freeRule+
				". Berlangganan kapan saja untuk membuka semua fitur; data tetap aman.", "trial:"+c.ID+":2", now)
			setTrial(2)
			r.Notices++
			continue
		}
		// Belum pernah membayar dan tidak aktif lama: dihapus, dengan pemberitahuan sebelumnya.
		since := c.CreatedAt
		if a.FreeSince != nil {
			since = *a.FreeSince
		}
		deleteAt := s.LastActivityOf(c.ID, since).Add(InactiveDays * day)
		var warnedAt *time.Time
		if c.TrialNoticeLevel >= 3 {
			var v sql.NullInt64
			if s.DB.QueryRow(`SELECT max(created_at) FROM notifications WHERE tenant_id = ? AND title = ?`, c.ID, inactiveTitle).Scan(&v) == nil && v.Valid {
				t := time.Unix(v.Int64, 0)
				warnedAt = &t
			}
		}
		if warnedAt != nil {
			until := warnedAt.Add(InactiveNoticeDays * day)
			if deleteAt.After(until) {
				until = deleteAt
			}
			if !now.Before(until) {
				name, err := s.DeleteCompany(c, "Paket "+free.Name+" tidak aktif "+strconv.Itoa(InactiveDays)+" hari")
				if err != nil {
					// Mis. pengguna usaha ini juga tercatat di usaha lain. Biarkan untuk dicek Super Admin.
					slog.Error("[langganan] gagal menghapus "+c.Name, "err", err)
				} else {
					r.Deleted = append(r.Deleted, name)
				}
				continue
			}
		}
		if deleteAt.Sub(now) <= InactiveNoticeDays*day {
			if c.TrialNoticeLevel < 3 {
				// Tanggal hapus dihitung dari sekarang supaya pemilik selalu punya waktu InactiveNoticeDays hari.
				at := now.Add(InactiveNoticeDays * day)
				if deleteAt.After(at) {
					at = deleteAt
				}
				s.notify(c, inactiveTitle, c.Name+" tidak dipakai selama berbulan-bulan. Semua data akan dihapus pada "+FormatDateLong(at)+
					". Cukup login atau catat satu transaksi untuk membatalkannya, atau unduh data dulu.", "trial:"+c.ID+":3", now)
				setTrial(3)
				r.Notices++
			}
		} else if c.TrialNoticeLevel >= 3 {
			// Aktif lagi setelah diperingatkan: batal dihapus.
			setTrial(2)
		}
	}
	return r
}

func jsCeil(f float64) float64 {
	i := float64(int64(f))
	if f > i {
		return i + 1
	}
	return i
}

// SendDailySummaries: ringkasan harian WA ke nomor setiap usaha berbayar, mulai pukul 21.00 WIB.
// Aman dipanggil tiap jam: ref per hari mencegah kiriman ganda.
func (s *Store) SendDailySummaries(now time.Time) int {
	if _, _, ok := WaConfigured(); !ok || !s.WaSettings().DailySummary {
		return 0
	}
	wib := now.In(WIB)
	if wib.Hour() < 21 {
		return 0
	}
	dayKey := wib.Format("2006-01-02")
	rows, err := s.DB.Query(`SELECT `+tenantCols+` FROM tenants WHERE slug != ? AND status = 'active'`, PlatformSlug)
	if err != nil {
		return 0
	}
	var list []*Tenant
	for rows.Next() {
		if t, e := scanTenant(rows); e == nil {
			list = append(list, t)
		}
	}
	rows.Close()
	n := 0
	for _, t := range list {
		if t.Phone == nil || *t.Phone == "" {
			continue
		}
		// Ringkasan WA hanya untuk pelanggan berbayar (nomor trial belum terverifikasi; paket Gratis tanpa WA).
		c, _ := s.CompanyOf(t.ID)
		if c == nil {
			c = t
		}
		if AccessOf(c, now).State != "paid" {
			continue
		}
		today := s.DashboardSummary(t.ID, now).Today
		omzet := "\n\nOmzet: " + FormatRupiah(float64(today.Revenue))
		if today.Returns != 0 {
			omzet += "\nRetur: " + FormatRupiah(float64(today.Returns)) + "\nOmzet bersih: " + FormatRupiah(float64(today.NetRevenue))
		}
		text := "*Ringkasan " + PlainName(t.Name, 60) + "*\n" + dayKey + omzet +
			"\nTransaksi: " + strconv.FormatInt(today.Count, 10) + "\nLaba kotor: " + FormatRupiah(float64(today.GrossProfit))
		if today.Expenses != 0 {
			text += "\nBiaya: " + FormatRupiah(float64(today.Expenses))
		}
		if s.WaSendFor(t.ID, *t.Phone, text, "harian:"+t.ID+":"+dayKey) {
			n++
		}
	}
	return n
}

// firstSentence: kalimat pertama sebuah pesan ("... pada 6 Nov 2026 10.00. Perpanjang ..." → bagian sebelum ". ").
func firstSentence(m string) string {
	if i := strings.Index(m, ". "); i > 0 {
		return m[:i+1]
	}
	return m
}
