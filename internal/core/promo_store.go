package core

import (
	"database/sql"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const promoCols = `id, name, kind, active, start_date, end_date, days, time_from, time_to, product_id, get_product_id, promo_price,
	min_spend, discount_type, discount_value, max_discount, buy_qty, get_qty, limit_per_sale`

func scanPromo(r scanner) (Promo, error) {
	var p Promo
	var start, end, days, from, to, prod, getProd sql.NullString
	err := r.Scan(&p.ID, &p.Name, &p.Kind, &p.Active, &start, &end, &days, &from, &to, &prod, &getProd, &p.PromoPrice,
		&p.MinSpend, &p.DiscountType, &p.DiscountValue, &p.MaxDiscount, &p.BuyQty, &p.GetQty, &p.Limit)
	p.StartDate, p.EndDate, p.Days, p.TimeFrom, p.TimeTo, p.ProductID, p.GetProductID = start.String, end.String, days.String, from.String, to.String, prod.String, getProd.String
	return p, err
}

type promoQuerier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

// PromosOf: promo toko yang belum dihapus (aktif maupun tidak), urut nama.
func PromosOf(q promoQuerier, tenantID string) ([]Promo, error) {
	rows, err := q.Query(`SELECT `+promoCols+` FROM promos WHERE tenant_id = ? AND deleted_at IS NULL ORDER BY name, id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Promo{}
	for rows.Next() {
		p, err := scanPromo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Promos(tenantID string) []Promo {
	out, _ := PromosOf(s.DB, tenantID)
	if out == nil {
		out = []Promo{}
	}
	return out
}

var promoDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
var promoTimeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

type promoForm interface {
	Get(string) (string, bool)
}

func formStr(f promoForm, k string) string {
	v, _ := f.Get(k)
	return strings.TrimSpace(v)
}

func formInt(f promoForm, k string) (int64, bool) {
	v := strings.ReplaceAll(strings.ReplaceAll(formStr(f, k), ".", ""), ",", "")
	if v == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(v, 10, 64)
	return n, err == nil && n >= 0 && n <= 1_000_000_000
}

// SavePromo: buat (id kosong) atau ubah promo toko ini. Mengembalikan id.
func (s *Store) SavePromo(u *CurrentUser, f promoForm) (string, error) {
	if !CanManagePromos(u) {
		return "", BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	p := Promo{ID: formStr(f, "id"), Name: formStr(f, "name"), Kind: formStr(f, "kind"), StartDate: formStr(f, "startDate"), EndDate: formStr(f, "endDate"),
		TimeFrom: formStr(f, "timeFrom"), TimeTo: formStr(f, "timeTo"), ProductID: formStr(f, "productId"), GetProductID: formStr(f, "getProductId"),
		DiscountType: strings.ToUpper(formStr(f, "discountType"))}
	if v, has := f.Get("active"); has {
		p.Active = v == "on" || v == "true" || v == "1"
	} else {
		p.Active = p.ID == "" // promo baru langsung aktif; formulir ubah selalu mengirim "active"
	}
	if n := utf8.RuneCountInString(p.Name); n < 2 || n > 60 {
		return "", BusinessError("Nama promo 2–60 karakter")
	}
	nums := map[string]*int64{"promoPrice": &p.PromoPrice, "minSpend": &p.MinSpend, "discountValue": &p.DiscountValue, "maxDiscount": &p.MaxDiscount,
		"buyQty": &p.BuyQty, "getQty": &p.GetQty, "limitPerSale": &p.Limit}
	for k, dst := range nums {
		n, ok := formInt(f, k)
		if !ok {
			return "", BusinessError("Angka tidak valid: " + k)
		}
		*dst = n
	}
	// Hari: daftar 1..7 (bisa dari beberapa centang "days" atau teks "1,2,3").
	if d := formStr(f, "days"); d != "" {
		seen := map[string]bool{}
		var list []string
		for _, x := range strings.Split(d, ",") {
			x = strings.TrimSpace(x)
			if x == "" {
				continue
			}
			if len(x) != 1 || x < "1" || x > "7" {
				return "", BusinessError("Hari tidak valid")
			}
			if !seen[x] {
				seen[x] = true
				list = append(list, x)
			}
		}
		if len(list) == 7 {
			list = nil
		}
		sort.Strings(list)
		p.Days = strings.Join(list, ",")
	}
	for _, d := range []string{p.StartDate, p.EndDate} {
		if d != "" {
			if _, err := time.Parse("2006-01-02", d); err != nil || !promoDateRe.MatchString(d) {
				return "", BusinessError("Tanggal tidak valid")
			}
		}
	}
	if p.StartDate != "" && p.EndDate != "" && p.EndDate < p.StartDate {
		return "", BusinessError("Tanggal selesai harus sesudah tanggal mulai")
	}
	for _, t := range []string{p.TimeFrom, p.TimeTo} {
		if t != "" && !promoTimeRe.MatchString(t) {
			return "", BusinessError("Jam harus format JJ:MM, mis. 15:00")
		}
	}
	if p.TimeFrom != "" && p.TimeTo != "" && p.TimeTo <= p.TimeFrom {
		return "", BusinessError("Jam selesai harus sesudah jam mulai (promo tidak bisa melewati tengah malam)")
	}
	needProduct := func(id, label string) error {
		if id == "" {
			return BusinessError("Pilih " + label)
		}
		var x string
		if s.DB.QueryRow(`SELECT id FROM products WHERE id = ? AND tenant_id = ?`, id, u.TenantID).Scan(&x) != nil {
			return BusinessError(strings.ToUpper(label[:1]) + label[1:] + " tidak ditemukan")
		}
		return nil
	}
	switch p.Kind {
	case PromoPrice:
		if err := needProduct(p.ProductID, "produk"); err != nil {
			return "", err
		}
		p.GetProductID, p.MinSpend, p.DiscountValue, p.MaxDiscount, p.BuyQty, p.GetQty, p.Limit = "", 0, 0, 0, 0, 0, 0
	case PromoBXGY:
		if err := needProduct(p.ProductID, "produk yang dibeli"); err != nil {
			return "", err
		}
		if p.GetProductID == p.ProductID {
			p.GetProductID = ""
		}
		if p.GetProductID != "" {
			if err := needProduct(p.GetProductID, "produk gratis"); err != nil {
				return "", err
			}
		}
		if p.BuyQty < 1 || p.BuyQty > 100 || p.GetQty < 1 || p.GetQty > 100 {
			return "", BusinessError("Jumlah beli dan gratis 1–100")
		}
		if p.Limit > 1000 {
			return "", BusinessError("Batas gratis per struk maksimal 1.000")
		}
		p.PromoPrice, p.MinSpend, p.DiscountValue, p.MaxDiscount = 0, 0, 0, 0
	case PromoTebus:
		if err := needProduct(p.ProductID, "produk tebus"); err != nil {
			return "", err
		}
		if p.MinSpend < 1 {
			return "", BusinessError("Isi minimal belanja untuk tebus murah")
		}
		if p.Limit > 100 {
			return "", BusinessError("Batas tebus per struk maksimal 100")
		}
		p.GetProductID, p.DiscountValue, p.MaxDiscount, p.BuyQty, p.GetQty = "", 0, 0, 0, 0
	case PromoMinSpend:
		if p.MinSpend < 1 {
			return "", BusinessError("Isi minimal belanja")
		}
		if p.DiscountType != "AMOUNT" && p.DiscountType != "PERCENT" {
			return "", BusinessError("Pilih potongan rupiah atau persen")
		}
		if p.DiscountValue < 1 || (p.DiscountType == "PERCENT" && p.DiscountValue > 100) {
			return "", BusinessError("Besar potongan tidak valid (persen 1–100)")
		}
		p.ProductID, p.GetProductID, p.PromoPrice, p.BuyQty, p.GetQty, p.Limit = "", "", 0, 0, 0, 0
	default:
		return "", BusinessError("Jenis promo tidak dikenal")
	}
	if p.DiscountType == "" {
		p.DiscountType = "AMOUNT"
	}
	now := Now().Unix()
	nz := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	if p.ID == "" {
		var n int
		_ = s.DB.QueryRow(`SELECT count(*) FROM promos WHERE tenant_id = ? AND deleted_at IS NULL`, u.TenantID).Scan(&n)
		if n >= 200 {
			return "", BusinessError("Maksimal 200 promo per toko. Hapus promo lama dulu.")
		}
		p.ID = NewUUID()
		_, err := s.DB.Exec(`INSERT INTO promos (id, tenant_id, name, kind, active, start_date, end_date, days, time_from, time_to, product_id, get_product_id,
			promo_price, min_spend, discount_type, discount_value, max_discount, buy_qty, get_qty, limit_per_sale, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.ID, u.TenantID, p.Name, p.Kind, p.Active, nz(p.StartDate), nz(p.EndDate), nz(p.Days), nz(p.TimeFrom), nz(p.TimeTo), nz(p.ProductID), nz(p.GetProductID),
			p.PromoPrice, p.MinSpend, p.DiscountType, p.DiscountValue, p.MaxDiscount, p.BuyQty, p.GetQty, p.Limit, now, now)
		if err != nil {
			return "", err
		}
	} else {
		r, err := s.DB.Exec(`UPDATE promos SET name = ?, kind = ?, active = ?, start_date = ?, end_date = ?, days = ?, time_from = ?, time_to = ?, product_id = ?,
			get_product_id = ?, promo_price = ?, min_spend = ?, discount_type = ?, discount_value = ?, max_discount = ?, buy_qty = ?, get_qty = ?, limit_per_sale = ?,
			updated_at = ? WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`,
			p.Name, p.Kind, p.Active, nz(p.StartDate), nz(p.EndDate), nz(p.Days), nz(p.TimeFrom), nz(p.TimeTo), nz(p.ProductID), nz(p.GetProductID),
			p.PromoPrice, p.MinSpend, p.DiscountType, p.DiscountValue, p.MaxDiscount, p.BuyQty, p.GetQty, p.Limit, now, p.ID, u.TenantID)
		if err != nil {
			return "", err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return "", BusinessError("Promo tidak ditemukan")
		}
	}
	s.execAudit(u.TenantID, u.ID, "PROMO_SAVE", p.ID, p.Name)
	return p.ID, nil
}

func (s *Store) SetPromoActive(u *CurrentUser, id string, active bool) error {
	if !CanManagePromos(u) {
		return BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	r, err := s.DB.Exec(`UPDATE promos SET active = ?, updated_at = ? WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`, active, Now().Unix(), id, u.TenantID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return BusinessError("Promo tidak ditemukan")
	}
	return nil
}

// DeletePromo: hapus lunak (riwayat transaksi tetap menyebut nama promo).
func (s *Store) DeletePromo(u *CurrentUser, id string) error {
	if !CanManagePromos(u) {
		return BusinessError("Kamu tidak punya izin untuk aksi ini.")
	}
	r, err := s.DB.Exec(`UPDATE promos SET deleted_at = ?, active = 0 WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`, Now().Unix(), id, u.TenantID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n != 1 {
		return BusinessError("Promo tidak ditemukan")
	}
	s.execAudit(u.TenantID, u.ID, "PROMO_DELETE", id, "")
	return nil
}

// PromoUsage: pemakaian promo dalam rentang waktu (laporan).
type PromoUsage struct {
	PromoID string  `json:"promoId"`
	Name    string  `json:"name"`
	Kind    string  `json:"kind"`
	Sales   int64   `json:"sales"`
	Amount  int64   `json:"amount"`
	Qty     float64 `json:"qty"`
}

func (s *Store) PromoUsageBetween(tenantID string, from, to time.Time) []PromoUsage {
	out := []PromoUsage{}
	rows, err := s.DB.Query(`SELECT sp.promo_id, max(sp.name), max(sp.kind), count(DISTINCT sp.sale_id), coalesce(sum(sp.amount), 0), coalesce(sum(sp.qty), 0)
		FROM sale_promos sp JOIN sales s ON s.id = sp.sale_id
		WHERE sp.tenant_id = ? AND s.created_at >= ? AND s.created_at < ? AND s.status = 'PAID'
		GROUP BY sp.promo_id ORDER BY 5 DESC`, tenantID, from.Unix(), to.Unix())
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var u PromoUsage
		if rows.Scan(&u.PromoID, &u.Name, &u.Kind, &u.Sales, &u.Amount, &u.Qty) == nil {
			out = append(out, u)
		}
	}
	return out
}

// CanManagePromos: Owner, Admin, dan Manager toko.
func CanManagePromos(u *CurrentUser) bool { return u != nil && contains(SupervisorRoles, u.Role) }
