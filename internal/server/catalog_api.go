package server

import (
	"net/mail"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Padanan app/api/v1/{products,categories,customers,options}.

// publicBaseURL: APP_URL bila diisi, jika tidak dari header permintaan (proxy).
func publicBaseURL(c *gin.Context) string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_URL")), "/"); v != "" {
		return v
	}
	host := forwardedHeader(c, "X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	if host == "" {
		host = "localhost:3000"
	}
	proto := forwardedHeader(c, "X-Forwarded-Proto")
	if proto == "" {
		proto = "https"
		if strings.HasPrefix(host, "localhost") || strings.HasPrefix(host, "127.") {
			proto = "http"
		}
	}
	return proto + "://" + host
}

// mediaURL: gambar di server sendiri disimpan relatif (/media/…); aplikasi butuh alamat lengkap.
func mediaURL(base string, u *string) *string {
	if u == nil || !strings.HasPrefix(*u, "/media/") {
		return u
	}
	v := strings.TrimRight(base, "/") + *u
	return &v
}

type productRow struct {
	ID             string             `json:"id"`
	SKU            string             `json:"sku"`
	Barcode        *string            `json:"barcode"`
	Name           string             `json:"name"`
	ProductType    string             `json:"productType"`
	Unit           string             `json:"unit"`
	Price          int64              `json:"price"`
	MemberPrice    int64              `json:"memberPrice"`
	WholesalePrice int64              `json:"wholesalePrice"`
	Stock          float64            `json:"stock"`
	DecimalStock   bool               `json:"decimalStock"`
	Active         bool               `json:"active"`
	ImageURL       *string            `json:"imageUrl"`
	CategoryID     *string            `json:"categoryId"`
	Category       *string            `json:"category"`
	ParentID       *string            `json:"parentId"`
	VariantLabel   *string            `json:"variantLabel"`
	HasVariants    bool               `json:"hasVariants"`
	VariantAttrs   []core.VariantAttr `json:"variantAttrs"`
	Units          []core.ProductUnit `json:"units"`
	OptionGroupIDs []string           `json:"optionGroupIds"`
}

func (s *Server) apiProducts(c *gin.Context) {
	a := s.authenticate(c, core.PermProductsView)
	if a == nil {
		return
	}
	s = s.reading(c)
	q := core.ParseSearch(c.Query("q"))
	limit := parseLimit(c.Query("limit"), 50, 200)
	offset := parseOffset(c.Query("offset"))
	where, args := `p.tenant_id = ? AND p.deleted_at IS NULL`, []any{a.User.TenantID}
	if q != "" {
		like := "%" + q + "%"
		where += ` AND (lower(p.name) LIKE lower(?) OR lower(p.sku) LIKE lower(?) OR lower(p.barcode) LIKE lower(?) OR EXISTS (SELECT 1 FROM product_packagings u WHERE u.tenant_id = p.tenant_id AND u.product_id = p.id AND u.retired_at IS NULL AND lower(u.barcode) LIKE lower(?)))`
		args = append(args, like, like, like, like)
	}
	args = append(args, limit, offset)
	rows, err := s.db.Query(`SELECT p.id, p.sku, p.barcode, p.name, p.product_type, p.unit, p.price, p.member_price, p.wholesale_price,
		p.stock, p.decimal_stock, p.active, p.image_url, p.category_id, c.name, p.parent_id, p.variant_label, p.variant_options, p.has_variants
		FROM products p LEFT JOIN categories c ON p.category_id = c.id WHERE `+where+` ORDER BY p.created_at DESC, p.rowid DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		apiError(c, 500, "internal", "Data gagal dimuat.")
		return
	}
	items := []productRow{}
	var parents, ids []string
	for rows.Next() {
		var p productRow
		var opts *string
		if err := rows.Scan(&p.ID, &p.SKU, &p.Barcode, &p.Name, &p.ProductType, &p.Unit, &p.Price, &p.MemberPrice, &p.WholesalePrice,
			&p.Stock, &p.DecimalStock, &p.Active, &p.ImageURL, &p.CategoryID, &p.Category, &p.ParentID, &p.VariantLabel, &opts, &p.HasVariants); err != nil {
			rows.Close()
			apiError(c, 500, "internal", "Data gagal dimuat.")
			return
		}
		p.VariantAttrs = []core.VariantAttr{}
		if p.HasVariants {
			p.VariantAttrs = core.ParseVariantOptions(opts)
		}
		if p.ParentID == nil {
			parents = append(parents, p.ID)
		}
		items = append(items, p)
		ids = append(ids, p.ID)
	}
	rows.Close()
	var groups map[string][]string
	var units map[string][]core.ProductUnit
	core.Par(func() { groups, _ = core.ProductGroupIDs(s.db, a.User.TenantID, parents) },
		func() { units, err = core.ListProductUnits(s.db, a.User.TenantID, ids) })
	if err != nil {
		apiError(c, 500, "internal", "Data gagal dimuat.")
		return
	}
	base := publicBaseURL(c)
	for i := range items {
		items[i].Units = units[items[i].ID]
		items[i].OptionGroupIDs = []string{}
		if items[i].ParentID == nil && groups[items[i].ID] != nil {
			items[i].OptionGroupIDs = groups[items[i].ID]
		}
		items[i].ImageURL = mediaURL(base, items[i].ImageURL)
	}
	var next any
	if len(items) == limit {
		next = offset + limit
	}
	c.JSON(200, gin.H{"items": items, "nextOffset": next})
}

func (s *Server) apiCategories(c *gin.Context) {
	a := s.authenticate(c, core.PermProductsView)
	if a == nil {
		return
	}
	s = s.reading(c)
	rows, err := s.db.Query(`SELECT id, name FROM categories WHERE tenant_id = ? ORDER BY name ASC`, a.User.TenantID)
	if err != nil {
		apiError(c, 500, "internal", "Data gagal dimuat.")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, name string
		if rows.Scan(&id, &name) == nil {
			items = append(items, gin.H{"id": id, "name": name})
		}
	}
	c.JSON(200, gin.H{"items": items})
}

func (s *Server) apiOptions(c *gin.Context) {
	a := s.authenticate(c, core.PermProductsView)
	if a == nil {
		return
	}
	s = s.reading(c)
	items, err := core.ListOptionGroups(s.db, a.User.TenantID)
	if err != nil {
		apiError(c, 500, "internal", "Data gagal dimuat.")
		return
	}
	c.JSON(200, gin.H{"items": items})
}

func (s *Server) apiCustomers(c *gin.Context) {
	a := s.authenticate(c, core.PermCustomersManage)
	if a == nil {
		return
	}
	s = s.reading(c)
	q := core.ParseSearch(c.Query("q"))
	limit := parseLimit(c.Query("limit"), 50, 200)
	offset := parseOffset(c.Query("offset"))
	where, args := `tenant_id = ?`, []any{a.User.TenantID}
	if q != "" {
		like := "%" + q + "%"
		where += ` AND (lower(name) LIKE lower(?) OR lower(phone) LIKE lower(?))`
		args = append(args, like, like)
	}
	args = append(args, limit, offset)
	rows, err := s.db.Query(`SELECT id, name, phone, email, customer_type, points, address FROM customers WHERE `+where+` ORDER BY name ASC, id ASC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		apiError(c, 500, "internal", "Data gagal dimuat.")
		return
	}
	defer rows.Close()
	type cust struct {
		ID           string  `json:"id"`
		Name         string  `json:"name"`
		Phone        *string `json:"phone"`
		Email        *string `json:"email"`
		CustomerType string  `json:"customerType"`
		Points       int64   `json:"points"`
		Address      *string `json:"address"`
	}
	items := []cust{}
	for rows.Next() {
		var x cust
		if rows.Scan(&x.ID, &x.Name, &x.Phone, &x.Email, &x.CustomerType, &x.Points, &x.Address) == nil {
			items = append(items, x)
		}
	}
	var next any
	if len(items) == limit {
		next = offset + limit
	}
	c.JSON(200, gin.H{"items": items, "nextOffset": next})
}

var customerIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (s *Server) apiCreateCustomer(c *gin.Context) {
	a := s.authenticate(c, core.PermCustomersManage)
	if a == nil {
		return
	}
	var body map[string]any
	if !readJSON(c, &body) || body == nil {
		apiError(c, 400, "invalid_request", "Body harus berupa JSON objek.")
		return
	}
	str := func(k string) (string, bool) {
		v, has := body[k]
		if !has || v == nil {
			return "", true
		}
		sv, ok := v.(string)
		return strings.TrimSpace(sv), ok
	}
	name, ok1 := str("name")
	phone, ok2 := str("phone")
	email, ok3 := str("email")
	ctype, ok4 := str("customerType")
	address, ok5 := str("address")
	if !ok5 || utf8.RuneCountInString(address) > 200 {
		apiError(c, 422, "invalid_request", "Alamat maksimal 200 karakter")
		return
	}
	if !ok1 || name == "" {
		apiError(c, 422, "invalid_request", "Nama wajib diisi")
		return
	}
	if !ok2 || !ok3 || !ok4 || utf8.RuneCountInString(name) > 100 || utf8.RuneCountInString(phone) > 30 || utf8.RuneCountInString(email) > 120 {
		apiError(c, 422, "invalid_request", "Isian tidak valid")
		return
	}
	if email != "" {
		if m, err := mail.ParseAddress(email); err != nil || m.Address != email {
			apiError(c, 422, "invalid_request", "Email tidak valid")
			return
		}
	}
	if ctype == "" {
		ctype = "GENERAL"
	}
	if ctype != "GENERAL" && ctype != "MEMBER" && ctype != "WHOLESALE" {
		apiError(c, 422, "invalid_request", "Jenis pelanggan tidak valid")
		return
	}
	id := core.NewUUID()
	// Pelanggan yang dibuat di HP saat offline membawa id sendiri (UUID), supaya nota offline yang memakainya tetap
	// cocok. Kiriman ulang dengan id yang sama tidak membuat pelanggan kedua.
	if cid, okID := str("id"); okID && cid != "" {
		if !customerIDRe.MatchString(cid) {
			apiError(c, 422, "invalid_request", "Id pelanggan tidak valid")
			return
		}
		var owner string
		if s.db.QueryRow(`SELECT tenant_id FROM customers WHERE id = ?`, cid).Scan(&owner) == nil {
			if owner != a.User.TenantID {
				apiError(c, 422, "invalid_request", "Id pelanggan tidak valid")
				return
			}
			c.JSON(200, gin.H{"id": cid, "existing": true})
			return
		}
		id = cid
	}
	nullable := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	if _, err := s.db.Exec(`INSERT INTO customers (id, tenant_id, name, phone, email, customer_type, created_at, address) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.User.TenantID, name, nullable(phone), nullable(email), ctype, core.Now().Unix(), nullable(address)); err != nil {
		apiError(c, 500, "internal", "Pelanggan gagal disimpan.")
		return
	}
	c.JSON(201, gin.H{"id": id})
}
