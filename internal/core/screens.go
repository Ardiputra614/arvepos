package core

import (
	"database/sql"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"posgo/internal/content"
)

// Padanan lib/screen-data.ts: data satu layar aplikasi HP (GET /api/v1/data/<layar>), sama dengan halaman web.

type ScreenForbidden string

func (e ScreenForbidden) Error() string { return string(e) }

type ScreenNotFound string

func (e ScreenNotFound) Error() string { return string(e) }

const errScreenForbidden = ScreenForbidden("Kamu tidak punya izin untuk membuka layar ini.")

func need(u *CurrentUser, p string) error {
	if !UserCan(u, p) {
		return errScreenForbidden
	}
	return nil
}

var StockTypeLabel = map[string]string{"SALE": "Terjual", "RESTOCK": "Barang masuk", "ADJUST": "Koreksi", "VOID": "Transaksi dibatalkan", "RETURN": "Retur penjualan", "OPNAME": "Stock opname"}

var AuditLabel = map[string]string{
	"SALE_VOID": "Batal transaksi", "PRICE_CHANGE": "Ubah harga/modal", "STOCK_ADJUST": "Penyesuaian stok", "PASSWORD_RESET": "Reset password",
	"STORE_CREATE": "Usaha dibuat", "BUSINESS_TYPE_CHANGE": "Jenis usaha diubah", "OFFLINE_SALE": "Penjualan offline perlu dicek",
}

func labelOr(m map[string]string, k string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return k
}

// rowsAs: baris query menjadi objek JSON. spec berisi "kunci:jenis" per kolom, jenis: s (teks), n (angka), b (boolean), t (waktu).
func rowsAs(q querier, spec []string, query string, args ...any) []map[string]any {
	out := []map[string]any{}
	rows, err := q.Query(query, args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		vals := make([]any, len(spec))
		ptrs := make([]any, len(spec))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			slog.Warn("baca baris gagal", "err", err.Error())
			continue
		}
		m := make(map[string]any, len(spec))
		for i, sp := range spec {
			k, kind, _ := strings.Cut(sp, ":")
			m[k] = convert(vals[i], kind)
		}
		out = append(out, m)
	}
	return out
}

func convert(v any, kind string) any {
	if v == nil {
		return nil
	}
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	// PostgreSQL: sum()/avg() bigint datang sebagai numeric (teks), perbandingan sebagai bool.
	if str, ok := v.(string); ok && (kind == "n" || kind == "b" || kind == "t") {
		if i, err := strconv.ParseInt(str, 10, 64); err == nil {
			v = i
		} else if f, err := strconv.ParseFloat(str, 64); err == nil {
			v = f
		}
	}
	switch kind {
	case "b":
		switch x := v.(type) {
		case bool:
			return x
		case int64:
			return x != 0
		case float64:
			return x != 0
		}
		return false
	case "t":
		switch x := v.(type) {
		case int64:
			return JSTime(time.Unix(x, 0))
		case float64:
			return JSTime(time.Unix(int64(x), 0))
		}
		return nil
	case "n":
		switch x := v.(type) {
		case int64:
			return x
		case float64:
			return x
		}
	}
	return v
}

func (s *Store) Screen(u *CurrentUser, name string, q url.Values) (any, error) {
	switch name {
	case "notifications":
		if err := need(u, PermDashboardView); err != nil {
			return nil, err
		}
		items := rowsAs(s.DB, []string{"id:s", "title:s", "message:s", "read:b", "createdAt:t"},
			`SELECT id, title, message, read_at IS NOT NULL, created_at FROM notifications WHERE tenant_id = ? ORDER BY created_at DESC LIMIT 50`, u.TenantID)
		return map[string]any{"items": items}, nil

	case "categories":
		if err := need(u, PermProductsView); err != nil {
			return nil, err
		}
		items := rowsAs(s.DB, []string{"id:s", "name:s", "description:s", "products:n"},
			`SELECT c.id, c.name, m.description, (select count(*) from products p where p.category_id = c.id AND p.parent_id IS NULL AND p.deleted_at IS NULL) FROM categories c
			LEFT JOIN categories_meta m ON m.category_id = c.id WHERE c.tenant_id = ? ORDER BY c.name ASC`, u.TenantID)
		return map[string]any{"items": items}, nil

	case "product":
		return s.productScreen(u, q.Get("id"))

	case "options":
		if err := need(u, PermProductsView); err != nil {
			return nil, err
		}
		groups, _ := ListOptionGroups(s.DB, u.TenantID)
		if groups == nil {
			groups = []OptionGroup{}
		}
		return map[string]any{"items": groups}, nil

	case "stock":
		if err := need(u, PermStockManage); err != nil {
			return nil, err
		}
		low := rowsAs(s.DB, []string{"id:s", "name:s", "stock:n", "minStock:n", "unit:s"},
			`SELECT id, name, stock, min_stock, unit FROM products WHERE tenant_id = ? AND active = 1 AND product_type = 'PRODUCT' AND has_variants = 0
			AND stock <= min_stock ORDER BY stock ASC`, u.TenantID)
		history := rowsAs(s.DB, []string{"id:s", "type:s", "qty:n", "note:s", "createdAt:t", "product:s", "user:s"},
			`SELECT m.id, m.type, m.qty, m.note, m.created_at, p.name, us.name FROM stock_movements m JOIN products p ON m.product_id = p.id
			JOIN users us ON m.user_id = us.id WHERE m.tenant_id = ? ORDER BY m.created_at DESC LIMIT 50`, u.TenantID)
		for _, h := range history {
			h["typeLabel"] = labelOr(StockTypeLabel, h["type"].(string))
		}
		return map[string]any{"low": low, "history": history}, nil

	case "materials":
		if err := need(u, PermStockManage); err != nil {
			return nil, err
		}
		return map[string]any{
			"suppliers": rowsAs(s.DB, []string{"id:s", "name:s"}, `SELECT id, name FROM suppliers WHERE tenant_id = ? ORDER BY name ASC`, u.TenantID),
			"materials": rowsAs(s.DB, []string{"id:s", "sku:s", "name:s", "unit:s", "stock:n", "purchaseCost:n"},
				`SELECT id, sku, name, unit, stock, purchase_cost FROM materials WHERE tenant_id = ? ORDER BY name ASC`, u.TenantID),
			"recipes": rowsAs(s.DB, []string{"id:s", "productId:s", "product:s", "materialId:s", "material:s", "unit:s", "qty:n"},
				`SELECT r.id, r.product_id, p.name, r.material_id, m.name, m.unit, r.qty_per_unit FROM recipes r JOIN products p ON r.product_id = p.id
				JOIN materials m ON r.material_id = m.id WHERE r.tenant_id = ? ORDER BY p.name ASC`, u.TenantID),
			"purchases": rowsAs(s.DB, []string{"id:s", "material:s", "qty:n", "unitCost:n", "totalCost:n", "supplier:s", "purchasedAt:t"},
				`SELECT mp.id, m.name, mp.qty, mp.unit_cost, mp.total_cost, mp.supplier, mp.purchased_at FROM material_purchases mp
				JOIN materials m ON mp.material_id = m.id WHERE mp.tenant_id = ? ORDER BY mp.purchased_at DESC LIMIT 20`, u.TenantID),
		}, nil

	case "operations":
		all := Can(u.Role, PermDashboardView)
		if !all && !Can(u.Role, PermPosUse) {
			return nil, errScreenForbidden
		}
		where, args := `s.tenant_id = ?`, []any{u.TenantID}
		if !all {
			where += ` AND s.user_id = ?`
			args = append(args, u.ID)
		}
		shifts := rowsAs(s.DB, []string{"id:s", "user:s", "mine:b", "openedAt:t", "closedAt:t", "openingCash:n", "closingCash:n", "expectedCash:n", "difference:n", "note:s"},
			`SELECT s.id, us.name, s.user_id = ?, s.opened_at, s.closed_at, s.opening_cash, s.closing_cash, s.expected_cash, s.difference, s.note
			FROM cashier_shifts s JOIN users us ON s.user_id = us.id WHERE `+where+` ORDER BY s.opened_at DESC LIMIT 20`, append([]any{u.ID}, args...)...)
		canExpense := all && Can(u.Role, PermSettingsManage)
		canSupplier := all && Can(u.Role, PermProductsManage)
		expenses, suppliers := []map[string]any{}, []map[string]any{}
		if canExpense {
			expenses = rowsAs(s.DB, []string{"id:s", "category:s", "amount:n", "note:s", "expenseAt:t"},
				`SELECT id, category, amount, note, expense_at FROM expenses WHERE tenant_id = ? ORDER BY expense_at DESC LIMIT 30`, u.TenantID)
		}
		if canSupplier {
			suppliers = rowsAs(s.DB, []string{"id:s", "name:s", "phone:s", "address:s"},
				`SELECT id, name, phone, address FROM suppliers WHERE tenant_id = ? ORDER BY name ASC`, u.TenantID)
		}
		return map[string]any{"shifts": shifts, "expenses": expenses, "suppliers": suppliers, "canExpense": canExpense, "canSupplier": canSupplier}, nil

	case "users":
		if err := need(u, PermUsersManage); err != nil {
			return nil, err
		}
		roles := AssignableRoles(u.Role)
		roleList := make([]map[string]any, 0, len(roles))
		for _, r := range roles {
			roleList = append(roleList, map[string]any{"value": r, "label": roleLabel(r)})
		}
		items := rowsAs(s.DB, []string{"id:s", "name:s", "email:s", "role:s", "active:b"}, `SELECT id, name, email, role, active FROM users WHERE tenant_id = ? ORDER BY name ASC`, u.TenantID)
		for _, x := range items {
			role := x["role"].(string)
			x["roleLabel"] = roleLabel(role)
			x["me"] = x["id"] == u.ID
			x["editable"] = x["id"] != u.ID && contains(roles, role)
		}
		return map[string]any{"roles": roleList, "items": items}, nil

	case "audit":
		if err := need(u, PermUsersManage); err != nil {
			return nil, err
		}
		items := rowsAs(s.DB, []string{"id:s", "action:s", "detail:s", "createdAt:t", "user:s"},
			`SELECT a.id, a.action, a.detail, a.created_at, us.name FROM audit_logs a LEFT JOIN users us ON a.user_id = us.id
			WHERE a.tenant_id = ? ORDER BY a.created_at DESC LIMIT 200`, u.TenantID)
		for _, r := range items {
			r["label"] = labelOr(AuditLabel, r["action"].(string))
		}
		return map[string]any{"items": items}, nil

	case "settings":
		return s.settingsScreen(u)

	case "stores":
		return s.storesScreen(u)

	case "guide":
		g := s.GuidePublic()
		brand := s.Brand().Name
		fill := func(x string) string { return strings.ReplaceAll(x, "{brand}", brand) }
		all := q.Get("semua") == "1"
		arts := []map[string]any{}
		for _, a := range g.Articles {
			if !content.VisibleTo(a, u.Role) || !(all || content.RelevantFor(a, u.Role, u.BusinessType)) {
				continue
			}
			var img any
			if a.Image != "" {
				img = a.Image
			}
			arts = append(arts, map[string]any{"slug": a.Slug, "category": fill(a.Category), "title": fill(a.Title), "summary": fill(a.Summary), "body": fill(a.Body), "image": img})
		}
		return map[string]any{"title": fill(g.Title), "intro": fill(g.Intro), "articles": arts}, nil

	case "sale":
		return s.saleScreen(u, q.Get("id"))
	}
	return nil, ScreenNotFound("Layar tidak dikenal.")
}

// IsScreen: nama layar yang dikenal (dicek sebelum autentikasi, seperti versi Next.js).
func IsScreen(name string) bool {
	switch name {
	case "notifications", "categories", "product", "options", "stock", "materials", "operations", "users", "audit", "settings", "stores", "guide", "sale":
		return true
	}
	return false
}

func (s *Store) productScreen(u *CurrentUser, id string) (any, error) {
	if err := need(u, PermProductsView); err != nil {
		return nil, err
	}
	manage := Can(u.Role, PermProductsManage)
	cols := []string{"id:s", "sku:s", "barcode:s", "name:s", "description:s", "category:s", "productType:s", "unit:s", "price:n", "memberPrice:n", "wholesalePrice:n",
		"cost:n", "stock:n", "minStock:n", "decimalStock:b", "active:b", "imageUrl:s", "parentId:s", "hasVariants:b", "variantOptions:s", "drugClass:s"}
	rows := rowsAs(s.DB, cols, `SELECT p.id, p.sku, p.barcode, p.name, p.description, c.name, p.product_type, p.unit, p.price, p.member_price, p.wholesale_price,
		p.cost, p.stock, p.min_stock, p.decimal_stock, p.active, p.image_url, p.parent_id, p.has_variants, p.variant_options, p.drug_class
		FROM products p LEFT JOIN categories c ON p.category_id = c.id WHERE p.id = ? AND p.tenant_id = ? AND p.deleted_at IS NULL`, id, u.TenantID)
	if len(rows) == 0 {
		return nil, ScreenNotFound("Produk tidak ditemukan.")
	}
	x := rows[0]
	units, err := ListProductUnits(s.DB, u.TenantID, []string{id})
	if err != nil {
		return nil, err
	}
	x["units"] = units[id]
	if !manage {
		x["cost"] = nil
	}
	var vo *string
	if v, ok := x["variantOptions"].(string); ok {
		vo = &v
	}
	delete(x, "variantOptions")
	attrs := ParseVariantOptions(vo)
	if attrs == nil {
		attrs = []VariantAttr{}
	}
	x["variantAttrs"] = attrs
	variants := []map[string]any{}
	if x["hasVariants"] == true {
		variants = rowsAs(s.DB, []string{"id:s", "label:s", "sku:s", "barcode:s", "price:n", "memberPrice:n", "wholesalePrice:n", "cost:n", "stock:n", "active:b"},
			`SELECT id, variant_label, sku, barcode, price, member_price, wholesale_price, cost, stock, active FROM products WHERE tenant_id = ? AND parent_id = ?
			ORDER BY created_at ASC`, u.TenantID, id)
		for _, v := range variants {
			var l *string
			if s, ok := v["label"].(string); ok {
				l = &s
			}
			vals := ValuesOfLabel(l)
			if vals == nil {
				vals = []string{}
			}
			v["values"] = vals
			if !manage {
				v["cost"] = nil
			}
		}
	}
	x["variants"] = variants
	gids, _ := ProductGroupIDs(s.DB, u.TenantID, []string{id})
	ids := gids[id]
	if ids == nil {
		ids = []string{}
	}
	x["optionGroupIds"] = ids
	groups, _ := ListOptionGroups(s.DB, u.TenantID)
	if groups == nil {
		groups = []OptionGroup{}
	}
	x["optionGroups"] = groups
	return x, nil
}

func (s *Store) settingsScreen(u *CurrentUser) (any, error) {
	if err := need(u, PermSettingsManage); err != nil {
		return nil, err
	}
	now := Now()
	t, err := s.Tenant(u.TenantID)
	if err != nil || t == nil {
		return nil, ScreenNotFound("Usaha tidak ditemukan.")
	}
	company, _ := s.CompanyOf(t.ID)
	if company == nil {
		company = t
	}
	a := AccessOf(company, now)
	ent := s.EntitlementOf(company, now)
	var price any
	if IpaymuConfigured() {
		p, _ := s.PlanByCode(company.PlanCode)
		if p != nil {
			price = p.PriceMonthly
		} else {
			price = ent.PriceMonthly
		}
	}
	var payURL any
	if app := strings.TrimRight(os.Getenv("APP_URL"), "/"); app != "" {
		payURL = app + "/settings"
	}
	payments := rowsAs(s.DB, []string{"id:s", "months:n", "amount:n", "status:s", "createdAt:t"},
		`SELECT id, months, amount, status, created_at FROM payments WHERE tenant_id = ? ORDER BY created_at DESC LIMIT 10`, u.TenantID)
	return map[string]any{
		"store": map[string]any{"name": t.Name, "address": t.Address, "phone": t.Phone, "taxRate": t.TaxRate, "serviceRate": t.ServiceRate, "serviceLabel": t.ServiceLabel, "receiptFooter": t.ReceiptFooter,
			"provinceCode": t.ProvinceCode, "regencyCode": t.RegencyCode, "districtCode": t.DistrictCode,
			"provinceName": RegionName(deref(t.ProvinceCode)), "regencyName": RegionName(deref(t.RegencyCode)), "districtName": RegionName(deref(t.DistrictCode)),
			"businessType": t.BusinessType, "businessTypeLabel": businessTypeLabel(t.BusinessType)},
		"subscription": map[string]any{
			"state": a.State, "trialEndsAt": jsTime(a.TrialEndsAt), "trialDaysLeft": a.TrialDaysLeft, "deleteAt": nil,
			"planExpiresAt": jsTime(company.PlanExpiresAt), "isBranch": t.ParentTenantID != nil, "companyName": company.Name,
			"used": s.UsedQuota(company.ID), "quota": s.EffectiveQuota(company, now), "pricePerMonth": price,
			"planCode": ent.Code, "planName": ent.Name, "payUrl": payURL,
		},
		"payments": payments,
	}, nil
}

func businessTypeLabel(t string) string {
	if p, ok := BusinessTypeInfo[t]; ok {
		return p.Label
	}
	return t
}

// IpaymuConfigured: iPaymu dianggap siap bila VA, API key, dan APP_URL terisi.
func IpaymuConfigured() bool {
	return strings.TrimSpace(os.Getenv("IPAYMU_VA")) != "" && strings.TrimSpace(os.Getenv("IPAYMU_API_KEY")) != "" &&
		strings.TrimRight(strings.TrimSpace(os.Getenv("APP_URL")), "/") != ""
}

const MaxStoresPerOwner = 10

// GroupSummary: omzet hari ini dan 30 hari untuk semua usaha yang dimiliki akun ini.
func (s *Store) GroupSummary(userID string) ([]map[string]any, map[string]int64) {
	totals := map[string]int64{"todayTotal": 0, "todayCount": 0, "monthTotal": 0}
	rows := []map[string]any{}
	var owned []StoreRef
	for _, r := range s.StoresFor(userID) {
		if r.Role == "OWNER" {
			owned = append(owned, r)
		}
	}
	if len(owned) == 0 {
		return rows, totals
	}
	ids := make([]any, len(owned))
	for i, r := range owned {
		ids[i] = r.ID
	}
	type agg struct{ today, count, month int64 }
	by := map[string]agg{}
	today := DayKey(time.Now())
	q, err := s.DB.Query(`SELECT tenant_id, coalesce(sum(total), 0),
		coalesce(sum(case when date(created_at, 'unixepoch', '+7 hours') = ? then total else 0 end), 0),
		coalesce(sum(case when date(created_at, 'unixepoch', '+7 hours') = ? then 1 else 0 end), 0)
		FROM sales WHERE tenant_id IN (`+placeholders(len(ids))+`) AND status = 'PAID' AND created_at >= ? GROUP BY tenant_id`,
		append(append([]any{today, today}, ids...), time.Now().Add(-30*dayDur).Unix())...)
	if err == nil {
		for q.Next() {
			var id string
			var a agg
			if q.Scan(&id, &a.month, &a.today, &a.count) == nil {
				by[id] = a
			}
		}
		q.Close()
	}
	for _, r := range owned {
		a := by[r.ID]
		rows = append(rows, map[string]any{"id": r.ID, "name": r.Name, "businessType": r.BusinessType, "status": r.Status, "role": r.Role, "home": r.Home,
			"todayTotal": a.today, "todayCount": a.count, "monthTotal": a.month})
		totals["todayTotal"] += a.today
		totals["todayCount"] += a.count
		totals["monthTotal"] += a.month
	}
	return rows, totals
}

var SelectableTypes = []string{"UMUM", "RETAIL", "GROSIR", "CAFE", "BENGKEL", "LAUNDRY", "SALON"}

func (s *Store) storesScreen(u *CurrentUser) (any, error) {
	if u.Role != "OWNER" {
		return nil, ScreenForbidden("Hanya Owner yang bisa membuka Usaha saya.")
	}
	now := Now()
	rows, totals := s.GroupSummary(u.ID)
	company, _ := s.CompanyOf(u.TenantID)
	groupReport := true
	if company != nil {
		groupReport = s.EntitlementOf(company, now).FGroupReport
	}
	var groupPlan any
	if !groupReport {
		plans, _ := s.ListPlans(true)
		for _, p := range plans {
			if p.FGroupReport {
				groupPlan = p.Name
				break
			}
		}
	}
	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		id := r["id"].(string)
		isBranch := company != nil && id != company.ID
		items = append(items, map[string]any{"id": id, "name": r["name"], "businessType": r["businessType"], "status": r["status"], "current": id == u.TenantID, "isBranch": isBranch,
			"allowed": r["status"] == "active" && s.BranchStatusOf(id, now).Allowed, "todayTotal": r["todayTotal"], "todayCount": r["todayCount"], "monthTotal": r["monthTotal"]})
	}
	var tot any
	if groupReport {
		tot = totals
	}
	quota, used := 1, 1
	if company != nil {
		quota, used = s.EffectiveQuota(company, now), s.UsedQuota(company.ID)
	}
	types := make([]map[string]any, 0, len(SelectableTypes))
	for _, b := range SelectableTypes {
		types = append(types, map[string]any{"value": b, "label": businessTypeLabel(b)})
	}
	return map[string]any{"groupReport": groupReport, "groupReportPlan": groupPlan, "items": items, "totals": tot, "quota": quota, "used": used,
		"maxStores": MaxStoresPerOwner, "businessTypes": types, "currentBusinessType": u.BusinessType}, nil
}

func (s *Store) saleScreen(u *CurrentUser, id string) (any, error) {
	if err := need(u, PermSalesView); err != nil {
		return nil, err
	}
	rows := rowsAs(s.DB, []string{"id:s", "number:s", "status:s", "createdAt:t", "cashierId:s", "customerId:s", "subtotal:n", "discount:n", "tax:n", "serviceCharge:n", "total:n",
		"paid:n", "change:n", "paymentMethod:s", "paymentBank:s", "paymentRef:s", "orderStatus:s", "vehiclePlate:s", "serviceWorker:s",
		"creditAmount:n", "dueAmount:n", "dueAt:t", "deliveryAddress:s", "rxNumber:s", "rxDoctor:s", "rxPatient:s"},
		`SELECT id, number, status, created_at, cashier_id, customer_id, subtotal, discount, tax, service_charge, total, paid, change, payment_method, payment_bank, payment_ref,
		order_status, vehicle_plate, service_worker, credit_amount, due_amount, due_at, delivery_address, rx_number, rx_doctor, rx_patient FROM sales WHERE id = ? AND tenant_id = ?`, id, u.TenantID)
	if len(rows) == 0 || (u.Role == "CASHIER" && rows[0]["cashierId"] != u.ID) {
		return nil, ScreenNotFound("Penjualan tidak ditemukan.")
	}
	sale := rows[0]
	cashier := "-"
	var nm sql.NullString
	if s.DB.QueryRow(`SELECT name FROM users WHERE id = ?`, sale["cashierId"]).Scan(&nm) == nil && nm.Valid {
		cashier = nm.String
	}
	var customer any
	if cid, ok := sale["customerId"].(string); ok {
		var cn string
		if s.DB.QueryRow(`SELECT name FROM customers WHERE id = ?`, cid).Scan(&cn) == nil {
			customer = cn
		}
	}
	returned := map[string]float64{}
	if q, err := s.DB.Query(`SELECT ri.sale_item_id, coalesce(sum(ri.qty), 0) FROM sale_return_items ri JOIN sale_returns r ON ri.return_id = r.id
		WHERE r.sale_id = ? GROUP BY ri.sale_item_id`, id); err == nil {
		for q.Next() {
			var k string
			var v float64
			if q.Scan(&k, &v) == nil {
				returned[k] = v
			}
		}
		q.Close()
	}
	items := rowsAs(s.DB, []string{"id:s", "productId:s", "name:s", "options:s", "price:n", "qty:n", "subtotal:n", "isCustom:b", "unit:s", "decimal:b"},
		`SELECT i.id, i.product_id, i.name, i.options, i.price, i.qty, i.subtotal, i.is_custom, coalesce(i.unit_name, p.unit), CASE WHEN i.unit_factor = 1 AND p.decimal_stock = 1 THEN 1 ELSE 0 END FROM sale_items i
		LEFT JOIN products p ON p.id = i.product_id WHERE i.sale_id = ? ORDER BY i.rowid`, id)
	voided := sale["status"] == "VOID"
	for _, it := range items {
		hasProduct := it["productId"] != nil
		if hasProduct {
			if it["unit"] == nil {
				it["unit"] = "pcs"
			}
			if it["decimal"] == nil {
				it["decimal"] = false
			}
		} else {
			it["unit"], it["decimal"] = nil, false
		}
		it["returned"] = returned[it["id"].(string)]
		it["returnable"] = hasProduct && !voided
	}
	returns := rowsAs(s.DB, []string{"id:s", "amount:n", "reason:s", "createdAt:t"},
		`SELECT id, amount, reason, created_at FROM sale_returns WHERE sale_id = ? AND tenant_id = ? ORDER BY created_at DESC`, id, u.TenantID)
	delete(sale, "cashierId")
	delete(sale, "customerId")
	sale["cashier"], sale["customer"] = cashier, customer
	sale["canVoid"] = Can(u.Role, PermSalesVoid) && !voided
	due, _ := sale["dueAmount"].(float64)
	sale["canPayReceivable"] = !voided && due > 0 && Can(u.Role, PermPosUse)
	sale["receivablePayments"] = s.ReceivablePayments(u.TenantID, id)
	sale["items"], sale["returns"] = items, returns
	return sale, nil
}

// Rows: baris JSON umum untuk data halaman web (spec "kunci:s|n|b|t").
func (s *Store) Rows(spec []string, query string, args ...any) []map[string]any {
	return rowsAs(s.DB, spec, query, args...)
}
