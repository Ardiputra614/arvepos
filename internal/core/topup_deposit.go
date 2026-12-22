package core

import (
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"regexp"
	"strings"
	"time"
)

// Saldo deposit topup: isi lewat gateway pembayaran (iPaymu atau Tripay), penarikan (transfer manual Super Admin), koreksi, dan untung toko.

func (s *Store) requireCompanyManager(u *CurrentUser) (*Tenant, error) {
	if !Can(u.Role, PermSettingsManage) {
		return nil, BusinessError("Hanya Owner/Admin yang bisa mengelola saldo topup.")
	}
	c, err := s.companyFor(u.TenantID)
	if err != nil {
		return nil, err
	}
	if c.ID != u.TenantID {
		return nil, BusinessError("Saldo topup dikelola di usaha induk: " + c.Name + ".")
	}
	return c, nil
}

// CreateDepositTopup: tagihan isi saldo di gateway aktif.
func (s *Store) CreateDepositTopup(u *CurrentUser, amountRaw float64) (id, payURL string, err error) {
	company, err := s.requireCompanyManager(u)
	if err != nil {
		return "", "", err
	}
	p := s.PlatformTopup()
	if !s.TopupOn() {
		return "", "", BusinessError("Menu Topup sedang tidak aktif.")
	}
	gateway := ActiveGateway()
	if gateway == "" {
		return "", "", BusinessError("Pembayaran online belum dikonfigurasi. Hubungi penyedia layanan.")
	}
	a := JSRound(amountRaw)
	if math.IsNaN(a) || math.IsInf(a, 0) || int64(a) < p.MinDeposit {
		return "", "", BusinessError("Minimal isi saldo " + FormatRupiah(float64(p.MinDeposit)) + ".")
	}
	amount := int64(a)
	if amount > p.MaxDeposit {
		return "", "", BusinessError("Maksimal sekali isi " + FormatRupiah(float64(p.MaxDeposit)) + ".")
	}
	if company.DepositBalance+amount > p.MaxBalance {
		return "", "", BusinessError("Saldo maksimal " + FormatRupiah(float64(p.MaxBalance)) + ". Saldo sekarang " + FormatRupiah(float64(company.DepositBalance)) + ".")
	}
	if !s.allow("deposit:"+company.ID, 10, time.Hour) {
		return "", "", BusinessError("Terlalu banyak tagihan isi saldo. Coba lagi nanti.")
	}
	id = DepositPrefix + NewUUID()
	if _, e := s.DB.Exec(`INSERT INTO deposit_topups (id, tenant_id, amount, status, created_by, created_at, gateway) VALUES (?, ?, ?, 'PENDING', ?, ?, ?)`, id, company.ID, amount, u.ID, Now().Unix(), gateway); e != nil {
		return "", "", asBusiness(e, "Tagihan gagal dibuat. Coba lagi.", "buat tagihan isi saldo gagal")
	}
	url, session, meta, e := startPayment(gateway, id, amount, payMeta{Product: "Isi saldo topup " + company.Name, Name: u.Name, Email: u.Email, Return: "/topup/saldo"}, company.Phone)
	if e != nil {
		_, _ = s.DB.Exec(`UPDATE deposit_topups SET status = 'FAILED' WHERE id = ?`, id)
		var ie IpaymuError
		if errors.As(e, &ie) {
			return "", "", BusinessError(string(ie))
		}
		return "", "", BusinessError("Tagihan gagal dibuat. Coba lagi.")
	}
	_, _ = s.DB.Exec(`UPDATE deposit_topups SET session_id = ?, payment_url = ?, pay_meta = ? WHERE id = ?`, session, url, meta, id)
	return id, url, nil
}

// SettleDepositTopup: lunasi isi saldo dari status asli gateway-nya. Aman dipanggil berulang.
func (s *Store) SettleDepositTopup(id, trxID string) string {
	var tenantID, status, gateway string
	var amount int64
	var createdBy *string
	if s.DB.QueryRow(`SELECT tenant_id, status, amount, created_by, gateway FROM deposit_topups WHERE id = ?`, id).Scan(&tenantID, &status, &amount, &createdBy, &gateway) != nil {
		return "IGNORED"
	}
	if status == "PAID" {
		return "PAID"
	}
	st, err := checkTransaction(gateway, trxID)
	if err != nil {
		return "ERROR"
	}
	if st.ReferenceID == nil || *st.ReferenceID != id {
		return "IGNORED"
	}
	if st.Status == "PAID" && (st.Amount == nil || *st.Amount < float64(amount)) {
		return "IGNORED"
	}
	if st.Status != "PAID" {
		q, args := `UPDATE deposit_topups SET trx_id = ?`, []any{trxID}
		if st.Status != "PENDING" {
			q += `, status = ?`
			args = append(args, st.Status)
		}
		_, _ = s.DB.Exec(q+` WHERE id = ? AND status = 'PENDING'`, append(args, id)...)
		return st.Status
	}
	done := false
	err = s.tx(func(tx *sql.Tx) error {
		var x string
		if tx.QueryRow(`SELECT id FROM deposit_topups WHERE trx_id = ? AND status = 'PAID' AND id <> ?`, trxID, id).Scan(&x) == nil ||
			tx.QueryRow(`SELECT id FROM payments WHERE trx_id = ? AND status = 'PAID'`, trxID).Scan(&x) == nil {
			return nil
		}
		r, e := tx.Exec(`UPDATE deposit_topups SET status = 'PAID', trx_id = ?, paid_at = ? WHERE id = ? AND status <> 'PAID'`, trxID, Now().Unix(), id)
		if e != nil {
			return e
		}
		done = true
		if n, _ := r.RowsAffected(); n != 1 {
			return nil
		}
		note := "Isi saldo lewat " + GatewayLabel(gateway)
		_, e = moveDeposit(tx, tenantID, amount, ledgerEntry{Kind: "TOPUP", RefID: &id, Note: &note, UserID: createdBy})
		return e
	})
	if err != nil {
		slog.Error("lunasi isi saldo gagal", "err", err)
		return "ERROR"
	}
	if !done {
		return "IGNORED"
	}
	s.NotifyTenant(tenantID, "Saldo topup bertambah", "Isi saldo "+FormatRupiah(float64(amount))+" berhasil.")
	s.publish(tenantID, "topup")
	return "PAID"
}

// ReconcileDepositTopups: cocokkan isi saldo PENDING dengan gateway-nya.
func (s *Store) ReconcileDepositTopups(id string, now time.Time) (checked, paid int) {
	cfg := Ipaymu()
	since := now.Add(-ReconcileWindow)
	q, args := `SELECT id, trx_id, gateway FROM deposit_topups WHERE status IN ('PENDING', 'EXPIRED') AND created_at >= ?`, []any{since.Unix()}
	if id != "" {
		q += ` AND id = ?`
		args = append(args, id)
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return 0, 0
	}
	type dep struct {
		id      string
		trx     *string
		gateway string
	}
	var pending []dep
	for rows.Next() {
		var d dep
		if rows.Scan(&d.id, &d.trx, &d.gateway) == nil {
			pending = append(pending, d)
		}
	}
	rows.Close()
	if len(pending) == 0 {
		return 0, 0
	}
	left := map[string]bool{}
	for _, d := range pending {
		if d.gateway != GatewayTripay && cfg != nil {
			left[d.id] = true // boleh dicari di riwayat iPaymu
		}
	}
	for _, d := range pending {
		if d.trx == nil || *d.trx == "" {
			continue
		}
		if s.SettleDepositTopup(d.id, *d.trx) == "PAID" {
			paid++
		}
		delete(left, d.id)
	}
	for page := 1; len(left) > 0 && page <= 5; page++ {
		items, total, err := ipaymuHistory(cfg, DayKey(since), DayKey(now), page)
		if err != nil {
			slog.Error("[ipaymu] cek riwayat isi saldo gagal", "err", err)
			break
		}
		for _, it := range items {
			if it.ReferenceID == nil || !left[*it.ReferenceID] {
				continue
			}
			delete(left, *it.ReferenceID)
			if s.SettleDepositTopup(*it.ReferenceID, it.TransactionID) == "PAID" {
				paid++
			}
		}
		if page >= total {
			break
		}
	}
	s.ExpireStaleDeposits(now)
	return len(pending), paid
}

// ExpireStaleDeposits: isi saldo yang lewat batas bayar ditandai kedaluwarsa.
func (s *Store) ExpireStaleDeposits(now time.Time) int64 {
	r, err := s.DB.Exec(`UPDATE deposit_topups SET status = 'EXPIRED' WHERE status = 'PENDING' AND created_at <= ?`, now.Add(-PaymentExpire).Unix())
	if err != nil {
		return 0
	}
	n, _ := r.RowsAffected()
	return n
}

// ---------- Penarikan ----------

const WithdrawSLADays = 3

func WithdrawalDueAt(created time.Time) time.Time {
	return created.Add(WithdrawSLADays * 24 * time.Hour)
}

var accountNoRe = regexp.MustCompile(`^[0-9 -]{5,30}$`)

type WithdrawInput struct {
	Amount                           float64
	BankName, AccountNo, AccountName string
	Note                             string
}

func (s *Store) NextWithdrawalAt(companyID string, cooldownDays int) *time.Time {
	if cooldownDays <= 0 {
		return nil
	}
	var at sql.NullInt64
	s.DB.QueryRow(`SELECT max(processed_at) FROM deposit_withdrawals WHERE tenant_id = ? AND status = 'PAID'`, companyID).Scan(&at)
	if !at.Valid {
		return nil
	}
	t := time.Unix(at.Int64, 0).Add(time.Duration(cooldownDays) * 24 * time.Hour)
	return &t
}

func (s *Store) RequestWithdrawal(u *CurrentUser, in WithdrawInput) (string, error) {
	company, err := s.requireCompanyManager(u)
	if err != nil {
		return "", err
	}
	if math.IsNaN(in.Amount) || in.Amount != math.Trunc(in.Amount) || in.Amount < 1 {
		return "", BusinessError("Nominal penarikan tidak valid.")
	}
	bank, accNo, accName := strings.TrimSpace(in.BankName), strings.TrimSpace(in.AccountNo), strings.TrimSpace(in.AccountName)
	note := strings.TrimSpace(in.Note)
	switch {
	case JSLen(bank) < 2:
		return "", BusinessError("Nama bank wajib diisi")
	case JSLen(bank) > 40:
		return "", BusinessError("Nama bank maksimal 40 karakter")
	case !accountNoRe.MatchString(accNo):
		return "", BusinessError("Nomor rekening tidak valid")
	case JSLen(accName) < 2:
		return "", BusinessError("Nama pemilik rekening wajib diisi")
	case JSLen(accName) > 80:
		return "", BusinessError("Nama pemilik rekening maksimal 80 karakter")
	case JSLen(note) > 200:
		return "", BusinessError("Catatan maksimal 200 karakter")
	}
	amount := int64(in.Amount)
	p := s.PlatformTopup()
	if amount < p.WithdrawMin {
		return "", BusinessError("Minimal penarikan " + FormatRupiah(float64(p.WithdrawMin)) + ".")
	}
	fee := WithdrawalFee(amount, p)
	if amount <= fee {
		return "", BusinessError("Nominal harus lebih dari biaya penarikan " + FormatRupiah(float64(fee)) + ".")
	}
	var x string
	if s.DB.QueryRow(`SELECT id FROM deposit_withdrawals WHERE tenant_id = ? AND status = 'REQUESTED'`, company.ID).Scan(&x) == nil {
		return "", BusinessError("Masih ada penarikan yang belum diproses. Tunggu sampai selesai.")
	}
	if next := s.NextWithdrawalAt(company.ID, p.WithdrawCooldownDays); next != nil && next.After(time.Now()) {
		return "", BusinessError("Penarikan berikutnya bisa diajukan mulai " + FormatDateTime(*next) + " (jeda " + itoa(p.WithdrawCooldownDays) + " hari).")
	}
	acc := dashSpace.ReplaceAllString(accNo, "")
	wid := NewUUID()
	created := Now()
	err = s.tx(func(tx *sql.Tx) error {
		if _, e := tx.Exec(`INSERT INTO deposit_withdrawals (id, tenant_id, amount, fee, bank_name, account_no, account_name, status, note, requested_by, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'REQUESTED', ?, ?, ?)`, wid, company.ID, amount, fee, bank, acc, accName, nilIfEmpty(note), u.ID, created.Unix()); e != nil {
			return e
		}
		n := "Penarikan ke " + bank + " " + acc
		uid := u.ID
		_, e := moveDeposit(tx, company.ID, -amount, ledgerEntry{Kind: "WITHDRAW", RefID: &wid, Note: &n, UserID: &uid})
		return e
	})
	if err != nil {
		return "", asBusiness(err, "Penarikan gagal diajukan.", "ajukan penarikan gagal")
	}
	msg := company.Name + " mengajukan penarikan saldo " + FormatRupiah(float64(amount)) + " (ditransfer " + FormatRupiah(float64(amount-fee)) + ") ke " + bank + " " + acc + " a.n. " + accName + "."
	due := FormatDateTime(WithdrawalDueAt(time.Unix(created.Unix(), 0)))
	s.NotifySuperAdmins("Permintaan penarikan saldo topup", msg+" Transfer paling lambat "+due+". Proses di Super Admin › Topup & saldo.")
	_, _ = s.DB.Exec(`UPDATE deposit_withdrawals SET reminded_at = ? WHERE id = ?`, Now().Unix(), wid)
	s.NotifyTenant(company.ID, "Penarikan saldo diajukan", msg+" Ditransfer paling lambat "+due+".")
	return "Penarikan diajukan. Saldo ditahan sampai ditransfer.", nil
}

func (s *Store) CancelWithdrawal(u *CurrentUser, id string) (string, error) {
	company, err := s.requireCompanyManager(u)
	if err != nil {
		return "", err
	}
	err = s.tx(func(tx *sql.Tx) error {
		var status string
		var amount int64
		if tx.QueryRow(`SELECT status, amount FROM deposit_withdrawals WHERE id = ? AND tenant_id = ?`, id, company.ID).Scan(&status, &amount) != nil || status != "REQUESTED" {
			return BusinessError("Penarikan sudah diproses atau tidak ditemukan.")
		}
		n := "Penarikan dibatalkan"
		uid := u.ID
		if _, e := moveDeposit(tx, company.ID, amount, ledgerEntry{Kind: "WITHDRAW_RETURN", RefID: &id, Note: &n, UserID: &uid}); e != nil {
			return e
		}
		_, e := tx.Exec(`UPDATE deposit_withdrawals SET status = 'CANCELLED', processed_at = ? WHERE id = ?`, Now().Unix(), id)
		return e
	})
	if err != nil {
		return "", asBusiness(err, "Penarikan gagal dibatalkan.", "batal penarikan gagal")
	}
	s.NotifySuperAdmins("Penarikan saldo dibatalkan", company.Name+" membatalkan permintaan penarikan saldo. Tidak perlu ditransfer.")
	return "Penarikan dibatalkan, saldo dikembalikan.", nil
}

// RemindPendingWithdrawals: pengingat harian ke Super Admin (dipanggil tugas berkala tiap jam).
func (s *Store) RemindPendingWithdrawals(now time.Time) int {
	rows, err := s.DB.Query(`SELECT w.id, t.name, w.amount, w.fee, w.bank_name, w.account_no, w.created_at, w.reminded_at FROM deposit_withdrawals w
		LEFT JOIN tenants t ON t.id = w.tenant_id WHERE w.status = 'REQUESTED' ORDER BY w.rowid`)
	if err != nil {
		return 0
	}
	var ids []any
	var lines []string
	late := 0
	for rows.Next() {
		var id, bank, acc string
		var name *string
		var amount, fee, created int64
		var reminded sql.NullInt64
		if rows.Scan(&id, &name, &amount, &fee, &bank, &acc, &created, &reminded) != nil {
			continue
		}
		if reminded.Valid && now.Sub(time.Unix(reminded.Int64, 0)) < 24*time.Hour {
			continue
		}
		due := WithdrawalDueAt(time.Unix(created, 0))
		flag := ""
		if !due.After(now) {
			late++
			flag = ", TERLAMBAT"
		}
		n := "-"
		if name != nil {
			n = *name
		}
		ids = append(ids, id)
		lines = append(lines, "- "+n+": "+FormatRupiah(float64(amount-fee))+" ke "+bank+" "+acc+" (batas "+FormatDateTime(due)+flag+")")
	}
	rows.Close()
	if len(ids) == 0 {
		return 0
	}
	title := itoa(len(ids)) + " penarikan saldo menunggu transfer"
	if late > 0 {
		title = itoa(late) + " penarikan saldo TERLAMBAT"
	}
	s.NotifySuperAdmins(title, "Penarikan saldo topup yang belum diproses:\n"+strings.Join(lines, "\n")+"\n\nProses di Super Admin › Topup & saldo.")
	_, _ = s.DB.Exec(`UPDATE deposit_withdrawals SET reminded_at = ? WHERE id IN (`+placeholders(len(ids))+`)`, append([]any{now.Unix()}, ids...)...)
	return len(ids)
}

// ProcessWithdrawal: Super Admin menandai sudah ditransfer, atau menolak (saldo kembali).
func (s *Store) ProcessWithdrawal(admin *CurrentUser, id, decision, note string) (string, error) {
	if !Can(admin.Role, PermPlatformManage) {
		return "", BusinessError("Khusus Super Admin.")
	}
	if decision != "PAID" && decision != "REJECTED" {
		return "", BusinessError("Keputusan tidak valid.")
	}
	adminNote := cut200(strings.TrimSpace(note))
	if decision == "REJECTED" && adminNote == "" {
		return "", BusinessError("Tulis alasan penolakan.")
	}
	var tenantID, bank, acc, accName string
	var amount, fee int64
	err := s.tx(func(tx *sql.Tx) error {
		var status string
		if tx.QueryRow(`SELECT tenant_id, status, amount, fee, bank_name, account_no, account_name FROM deposit_withdrawals WHERE id = ?`, id).
			Scan(&tenantID, &status, &amount, &fee, &bank, &acc, &accName) != nil || status != "REQUESTED" {
			return BusinessError("Permintaan sudah diproses atau tidak ditemukan.")
		}
		uid := admin.ID
		if decision == "REJECTED" {
			n := "Penarikan ditolak: " + adminNote
			if _, e := moveDeposit(tx, tenantID, amount, ledgerEntry{Kind: "WITHDRAW_RETURN", RefID: &id, Note: &n, UserID: &uid}); e != nil {
				return e
			}
		}
		_, e := tx.Exec(`UPDATE deposit_withdrawals SET status = ?, admin_note = ?, processed_by = ?, processed_at = ? WHERE id = ?`, decision, nilIfEmpty(adminNote), admin.ID, Now().Unix(), id)
		return e
	})
	if err != nil {
		return "", asBusiness(err, "Penarikan gagal diproses.", "proses penarikan gagal")
	}
	if decision == "PAID" {
		extra := ""
		if adminNote != "" {
			extra = " Catatan: " + adminNote
		}
		s.NotifyTenant(tenantID, "Penarikan saldo sudah ditransfer", FormatRupiah(float64(amount-fee))+" sudah ditransfer ke "+bank+" "+acc+" a.n. "+accName+"."+extra)
		return "Ditandai sudah ditransfer.", nil
	}
	s.NotifyTenant(tenantID, "Penarikan saldo ditolak", "Penarikan "+FormatRupiah(float64(amount))+" ditolak: "+adminNote+". Saldo sudah dikembalikan.")
	return "Ditolak, saldo dikembalikan.", nil
}

// AdjustDeposit: Super Admin mengoreksi saldo usaha (mis. salah transfer).
func (s *Store) AdjustDeposit(admin *CurrentUser, tenantID string, amountRaw float64, note string) (string, error) {
	if !Can(admin.Role, PermPlatformManage) {
		return "", BusinessError("Khusus Super Admin.")
	}
	a := JSRound(amountRaw)
	if math.IsNaN(a) || math.IsInf(a, 0) || a == 0 || math.Abs(a) > 100_000_000 {
		return "", BusinessError("Nominal koreksi tidak valid.")
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return "", BusinessError("Tulis alasan koreksi.")
	}
	c, _ := s.CompanyOf(tenantID)
	if c == nil || c.ID != tenantID {
		return "", BusinessError("Usaha induk tidak ditemukan.")
	}
	amount := int64(a)
	n := cut200(note)
	uid := admin.ID
	if err := s.tx(func(tx *sql.Tx) error {
		_, e := moveDeposit(tx, tenantID, amount, ledgerEntry{Kind: "ADJUST", Note: &n, UserID: &uid})
		return e
	}); err != nil {
		return "", asBusiness(err, "Koreksi gagal.", "koreksi saldo gagal")
	}
	verb := "dikurangi"
	if amount > 0 {
		verb = "ditambah"
	}
	s.NotifyTenant(tenantID, "Koreksi saldo topup", "Saldo topup "+verb+" "+FormatRupiah(math.Abs(float64(amount)))+": "+note)
	return "Saldo dikoreksi.", nil
}

// DepositOverview: data halaman Saldo untuk Owner/Admin.
func (s *Store) DepositOverview(u *CurrentUser) (map[string]any, error) {
	company, err := s.companyFor(u.TenantID)
	if err != nil {
		return nil, err
	}
	ledger := rowsAs(s.DB, []string{"id:s", "tenantId:s", "kind:s", "amount:n", "balanceAfter:n", "refId:s", "note:s", "userId:s", "createdAt:t"},
		`SELECT id, tenant_id, kind, amount, balance_after, ref_id, note, user_id, created_at FROM deposit_ledger WHERE tenant_id = ? ORDER BY created_at DESC LIMIT 100`, company.ID)
	withdrawals := rowsAs(s.DB, []string{"id:s", "tenantId:s", "amount:n", "fee:n", "bankName:s", "accountNo:s", "accountName:s", "status:s", "note:s", "adminNote:s",
		"requestedBy:s", "processedBy:s", "processedAt:t", "remindedAt:t", "createdAt:t"},
		`SELECT id, tenant_id, amount, fee, bank_name, account_no, account_name, status, note, admin_note, requested_by, processed_by, processed_at, reminded_at, created_at
		FROM deposit_withdrawals WHERE tenant_id = ? ORDER BY created_at DESC LIMIT 20`, company.ID)
	topups := rowsAs(s.DB, []string{"id:s", "tenantId:s", "amount:n", "status:s", "sessionId:s", "trxId:s", "paymentUrl:s", "createdBy:s", "paidAt:t", "createdAt:t"},
		`SELECT id, tenant_id, amount, status, session_id, trx_id, payment_url, created_by, paid_at, created_at FROM deposit_topups WHERE tenant_id = ? ORDER BY created_at DESC LIMIT 10`, company.ID)
	// Tautan bayar yang sudah lewat batas tidak ditawarkan lagi.
	now := Now()
	for _, t := range topups {
		created, ok := t["createdAt"].(JSTime)
		if !ok {
			continue
		}
		if st := EffectivePaymentStatus(t["status"].(string), time.Time(created), now); st != t["status"] {
			t["status"], t["paymentUrl"] = st, nil
		} else if st == "PENDING" {
			t["expiresAt"] = JSTime(PaymentExpiresAt(time.Time(created)))
		}
	}
	p := s.PlatformTopup()
	var next any
	if n := s.NextWithdrawalAt(company.ID, p.WithdrawCooldownDays); n != nil && n.After(time.Now()) {
		next = JSTime(*n)
	}
	return map[string]any{"isCompany": company.ID == u.TenantID, "companyName": company.Name, "balance": company.DepositBalance, "ledger": ledger,
		"withdrawals": withdrawals, "topups": topups, "settings": ParseTenantTopup(company.TopupSettings), "platform": p, "nextWithdrawalAt": next}, nil
}

var slugKeyRe = regexp.MustCompile(`^[a-z0-9-]{1,80}$`)

// SaveTenantMarkup: untung toko per transaksi (dan per layanan).
func (s *Store) SaveTenantMarkup(u *CurrentUser, markupRaw float64, byService map[string]string) (string, error) {
	company, err := s.requireCompanyManager(u)
	if err != nil {
		return "", err
	}
	m := JSRound(markupRaw)
	if math.IsNaN(m) || math.IsInf(m, 0) || m < 0 || m > 1_000_000 {
		return "", BusinessError("Untung per transaksi 0 sampai Rp 1.000.000.")
	}
	mk := int64(m)
	v := TenantTopup{Markup: &mk, MarkupByService: map[string]int64{}}
	for k, raw := range byService {
		if raw == "" {
			continue
		}
		n := JSRound(JSNumberString(raw))
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 1_000_000 || !slugKeyRe.MatchString(k) {
			continue
		}
		v.MarkupByService[k] = int64(n)
	}
	if _, err := s.DB.Exec(`UPDATE tenants SET topup_settings = ? WHERE id = ?`, JSONStringify(v), company.ID); err != nil {
		return "", asBusiness(err, "Untung topup gagal disimpan.", "simpan untung topup gagal")
	}
	return "Untung topup disimpan.", nil
}

// PlatformTopupOverview: ringkasan untuk Super Admin.
func (s *Store) PlatformTopupOverview() map[string]any {
	balances := rowsAs(s.DB, []string{"id:s", "name:s", "balance:n"},
		`SELECT id, name, deposit_balance FROM tenants WHERE parent_tenant_id IS NULL AND slug <> ? AND deposit_balance <> 0 ORDER BY deposit_balance DESC`, PlatformSlug)
	var total int64
	s.DB.QueryRow(`SELECT coalesce(sum(deposit_balance), 0) FROM tenants WHERE parent_tenant_id IS NULL AND slug <> ?`, PlatformSlug).Scan(&total)
	var count, failed int
	var revenue, platformProfit, storeProfit int64
	s.DB.QueryRow(`SELECT coalesce(sum(case when status <> 'FAILED' then 1 else 0 end), 0), coalesce(sum(case when status = 'FAILED' then 1 else 0 end), 0), coalesce(sum(case when status <> 'FAILED' then price else 0 end), 0),
		coalesce(sum(case when status <> 'FAILED' then cost - base_cost else 0 end), 0), coalesce(sum(case when status <> 'FAILED' then profit else 0 end), 0)
		FROM topup_orders WHERE created_at >= ?`, time.Now().Add(-30*24*time.Hour).Unix()).Scan(&count, &failed, &revenue, &platformProfit, &storeProfit)
	pending := []map[string]any{}
	if rows, err := s.DB.Query(`SELECT ` + topupCols + ` FROM topup_orders WHERE status = 'PENDING' ORDER BY created_at DESC LIMIT 50`); err == nil {
		var list []*topupOrder
		for rows.Next() {
			if o, err := scanTopup(rows); err == nil {
				list = append(list, o)
			}
		}
		rows.Close()
		for _, o := range list {
			v := TopupOrderView(o, true)
			v["tenantId"], v["customerNoRaw"], v["providerOrderId"], v["baseCost"] = o.TenantID, o.CustomerNo, o.ProviderOrderID, o.BaseCost
			v["tenantName"] = s.tenantName(o.TenantID)
			pending = append(pending, v)
		}
	}
	withdrawals := rowsAs(s.DB, []string{"id:s", "tenantId:s", "amount:n", "fee:n", "bankName:s", "accountNo:s", "accountName:s", "status:s", "note:s", "adminNote:s",
		"processedAt:t", "createdAt:t", "createdUnix:n"},
		`SELECT id, tenant_id, amount, fee, bank_name, account_no, account_name, status, note, admin_note, processed_at, created_at, created_at FROM deposit_withdrawals
		ORDER BY created_at DESC LIMIT 50`)
	for _, w := range withdrawals {
		due := WithdrawalDueAt(time.Unix(w["createdUnix"].(int64), 0))
		delete(w, "createdUnix")
		w["tenantName"] = s.tenantName(w["tenantId"].(string))
		w["dueAt"] = JSTime(due)
		w["late"] = w["status"] == "REQUESTED" && !due.After(time.Now())
	}
	return map[string]any{"totalBalance": total, "balances": balances,
		"last30":        map[string]any{"count": count, "revenue": revenue, "platformProfit": platformProfit, "storeProfit": storeProfit, "failed": failed},
		"pendingOrders": pending, "withdrawals": withdrawals}
}

func (s *Store) tenantName(id string) string {
	var n string
	if s.DB.QueryRow(`SELECT name FROM tenants WHERE id = ?`, id).Scan(&n) != nil {
		return "-"
	}
	return n
}
