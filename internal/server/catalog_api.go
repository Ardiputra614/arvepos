package server

import (
	"net/mail"
	"os"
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
	host := c.GetHeader("X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	if host == "" {
		host = "localhost:3000"
	}
	proto := c.GetHeader("X-Forwarded-Proto")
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
	OptionGroupIDs []string           `json:"optionGroupIds"`
}

func (s *Server) apiProducts(c *gin.Context) {
	a := s.authenticate(c, core.PermProductsView)
	if a == nil {
		return
	}
	q := core.ParseSearch(c.Query("q"))
	limit := parseLimit(c.Query("limit"), 50, 200)
	offset := parseOffset(c.Query("offset"))
	where, args := `p.tenant_id = ? AND p.deleted_at IS NULL`, []any{a.User.TenantID}
	if q != "" {
		like := "%" + q + "%"
		where += ` AND (p.name LIKE ? OR p.sku LIKE ? OR p.barcode LIKE ?)`
		args = append(args, like, like, like)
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
	var parents []string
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
	}
	rows.Close()
	groups, _ := core.ProductGroupIDs(s.db, a.User.TenantID, parents)
	base := publicBaseURL(c)
	for i := range items {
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
	q := core.ParseSearch(c.Query("q"))
	limit := parseLimit(c.Query("limit"), 50, 200)
	offset := parseOffset(c.Query("offset"))
	where, args := `tenant_id = ?`, []any{a.User.TenantID}
	if q != "" {
		like := "%" + q + "%"
		where += ` AND (name LIKE ? OR phone LIKE ?)`
		args = append(args, like, like)
	}
	args = append(args, limit, offset)
	rows, err := s.db.Query(`SELECT id, name, phone, email, customer_type, points FROM customers WHERE `+where+` ORDER BY name ASC, id ASC LIMIT ? OFFSET ?`, args...)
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
	}
	items := []cust{}
	for rows.Next() {
		var x cust
		if rows.Scan(&x.ID, &x.Name, &x.Phone, &x.Email, &x.CustomerType, &x.Points) == nil {
			items = append(items, x)
		}
	}
	var next any
	if len(items) == limit {
		next = offset + limit
	}
	c.JSON(200, gin.H{"items": items, "nextOffset": next})
}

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
	nullable := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	if _, err := s.db.Exec(`INSERT INTO customers (id, tenant_id, name, phone, email, customer_type, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, a.User.TenantID, name, nullable(phone), nullable(email), ctype, core.Now().Unix()); err != nil {
		apiError(c, 500, "internal", "Pelanggan gagal disimpan.")
		return
	}
	c.JSON(201, gin.H{"id": id})
}
