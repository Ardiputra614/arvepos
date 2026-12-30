package server

import (
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

var ymdOnly = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
var salesMethods = map[string]bool{"CASH": true, "QRIS": true, "CARD": true, "TRANSFER": true}

func init() {
	// Daftar penjualan dengan filter (padanan app/(app)/sales/page.tsx).
	page("sales", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermSalesView); err != nil {
			return nil, err
		}
		u := p.U
		where, args := []string{"s.tenant_id = ?"}, []any{u.TenantID}
		if !core.Can(u.Role, core.PermSalesVoid) && u.Role == "CASHIER" {
			where, args = append(where, "s.cashier_id = ?"), append(args, u.ID)
		}
		if f := p.Q("from"); ymdOnly.MatchString(f) {
			where, args = append(where, "s.created_at >= ?"), append(args, core.StartOfWibDay(f).Unix())
		}
		if t := p.Q("to"); ymdOnly.MatchString(t) {
			where, args = append(where, "s.created_at < ?"), append(args, core.StartOfWibDay(t).Add(24*time.Hour).Unix())
		}
		if m := p.Q("method"); salesMethods[m] {
			where, args = append(where, "s.payment_method = ?"), append(args, m)
		}
		if st := p.Q("status"); st == "PAID" || st == "VOID" {
			where, args = append(where, "s.status = ?"), append(args, st)
		}
		q := strings.TrimSpace(strings.NewReplacer("%", "", "_", "").Replace(p.Q("q")))
		if r := []rune(q); len(r) > 40 {
			q = string(r[:40])
		}
		if q != "" {
			where, args = append(where, "lower(s.number) LIKE lower(?)"), append(args, "%"+q+"%")
		}
		return gin.H{"rows": p.s.store.Rows([]string{"id:s", "number:s", "total:n", "method:s", "status:s", "createdAt:t", "cashier:s", "customer:s"},
			`SELECT s.id, s.number, s.total, s.payment_method, s.status, s.created_at, us.name, c.name FROM sales s JOIN users us ON s.cashier_id = us.id
			LEFT JOIN customers c ON s.customer_id = c.id WHERE `+strings.Join(where, " AND ")+` ORDER BY s.created_at DESC, s.number DESC LIMIT 200`, args...)}, nil
	})
}

func init() {
	// Detail struk (padanan app/(app)/sales/[id]/page.tsx).
	page("receivables", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermSalesView); err != nil {
			return nil, err
		}
		status := p.Q("status")
		items, sum, err := p.s.store.Receivables(p.U, status, p.Q("customerId"), p.Q("q"), 300)
		if err != nil {
			return nil, err
		}
		return gin.H{"items": items, "summary": sum, "status": status, "canPay": core.Can(p.U.Role, core.PermPosUse)}, nil
	})
	page("deliveries", func(p *pageCtx) (any, error) {
		if !core.CanDeliver(p.U.Role) {
			return nil, pageRedirect(core.HomeFor(p.U.Role))
		}
		filter := p.Q("status")
		items, counts, drivers, err := p.s.store.Deliveries(p.U, filter, p.Q("q"), p.Q("driver"), p.Now)
		if err != nil {
			return nil, err
		}
		return gin.H{"items": items, "counts": counts, "drivers": drivers, "today": core.DayKey(p.Now)}, nil
	})
	page("sale", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermSalesView); err != nil {
			return nil, err
		}
		u, st := p.U, p.s.store
		rows := st.Rows([]string{"id:s", "number:s", "cashierId:s", "customerId:s", "subtotal:n", "discount:n", "tax:n", "serviceCharge:n", "total:n", "paid:n", "change:n", "paymentMethod:s",
			"status:s", "createdAt:t", "cogs:n", "grossProfit:n", "orderStatus:s", "vehiclePlate:s", "serviceWorker:s", "paymentBank:s", "paymentRef:s", "dineOption:s",
			"pointsEarned:n", "pointsRedeemed:n", "customerType:s", "creditAmount:n", "dueAmount:n", "dueAt:t", "deliveryAddress:s", "promoDiscount:n", "rounding:n", "rxNumber:s", "rxDoctor:s", "rxPatient:s",
			"orderSource:s", "tableNo:s", "orderName:s", "note:s", "readyAt:t", "deliveryFee:n"},
			`SELECT id, number, cashier_id, customer_id, subtotal, discount, tax, service_charge, total, paid, change, payment_method, status, created_at, cogs, gross_profit, order_status,
			vehicle_plate, service_worker, payment_bank, payment_ref, dine_option, points_earned, points_redeemed, customer_type, credit_amount, due_amount, due_at, delivery_address,
			promo_discount, rounding, rx_number, rx_doctor, rx_patient, order_source, table_no, order_name, note, ready_at, delivery_fee FROM sales WHERE id = ? AND tenant_id = ?`, p.Q("id"), u.TenantID)
		if len(rows) == 0 {
			return nil, pageRedirect("/404")
		}
		sale := rows[0]
		if u.Role == "CASHIER" && sale["cashierId"] != u.ID {
			return nil, pageRedirect("/404")
		}
		id := sale["id"].(string)
		var receivable []core.ReceivablePayment
		var batches, items, cashier, custRows, returnedRows, infoRows, returns, promos []map[string]any
		var ticket any
		var logo any
		var supervisors []core.Supervisor
		var deliveries []core.Delivery
		tenant, _ := st.Tenant(u.TenantID)
		// Transaksinya sudah dipastikan milik toko ini; rinciannya dibaca bersamaan (lihat core.Par).
		core.Par(func() { receivable = st.ReceivablePayments(u.TenantID, id) }, func() {
			batches = st.Rows([]string{"name:s", "batchNo:s", "expiresAt:t", "qty:n"}, `SELECT p.name, b.batch_no, b.expires_at, sb.qty FROM sale_batches sb
			JOIN product_batches b ON b.id = sb.batch_id JOIN products p ON p.id = sb.product_id WHERE sb.sale_id = ? AND sb.tenant_id = ? AND sb.qty > 0 ORDER BY sb.rowid`, id, u.TenantID)
		}, func() {
			items = st.Rows([]string{"id:s", "productId:s", "name:s", "price:n", "qty:n", "subtotal:n", "options:s", "customDescription:s", "isCustom:b", "unit:s"},
				`SELECT id, product_id, name, price, qty, subtotal, options, custom_description, is_custom, unit_name FROM sale_items WHERE sale_id = ?`, id)
		}, func() {
			cashier = st.Rows([]string{"name:s"}, `SELECT name FROM users WHERE id = ?`, sale["cashierId"])
		}, func() {
			if sale["customerId"] != nil {
				custRows = st.Rows([]string{"name:s", "phone:s"}, `SELECT name, phone FROM customers WHERE id = ?`, sale["customerId"])
			}
		}, func() {
			returnedRows = st.Rows([]string{"id:s", "qty:n"}, `SELECT ri.sale_item_id, coalesce(sum(ri.qty), 0) FROM sale_return_items ri JOIN sale_returns r ON ri.return_id = r.id
			WHERE r.sale_id = ? GROUP BY ri.sale_item_id`, id)
		}, func() {
			infoRows = st.Rows([]string{"id:s", "unit:s", "decimalStock:b"}, `SELECT id, unit, decimal_stock FROM products WHERE tenant_id = ? AND id IN (SELECT product_id FROM sale_items WHERE sale_id = ?)`, u.TenantID, id)
		}, func() {
			returns = st.Rows([]string{"id:s", "amount:n", "reason:s", "createdAt:t"}, `SELECT id, amount, reason, created_at FROM sale_returns WHERE sale_id = ? AND tenant_id = ? ORDER BY created_at DESC`, id, u.TenantID)
		}, func() {
			if t := st.TicketForSale(u.TenantID, id); t != nil {
				ticket = core.TicketJSON(t)
			}
		}, func() {
			if tenant != nil {
				if l := st.ReceiptLogoFor(tenant); l != nil {
					logo = l
				}
			}
		}, func() {
			promos = st.Rows([]string{"name:s", "kind:s", "amount:n"}, `SELECT name, kind, amount FROM sale_promos WHERE sale_id = ? ORDER BY rowid`, id)
		},
			func() { supervisors = st.Supervisors(u.TenantID, false) },
			func() { deliveries = st.SaleDeliveries(u, id, p.Now) })
		sale["deliveries"] = deliveries
		sale["receivablePayments"], sale["batches"] = receivable, batches
		var customer any
		if len(custRows) > 0 {
			customer = custRows[0]
		}
		returned := map[string]float64{}
		for _, r := range returnedRows {
			returned[r["id"].(string)] = toF(r["qty"])
		}
		info := map[string]map[string]any{}
		for _, r := range infoRows {
			info[r["id"].(string)] = r
		}
		returnItems := []gin.H{}
		for _, it := range items {
			pid, ok := it["productId"].(string)
			if !ok || pid == "" {
				continue
			}
			name := it["name"].(string)
			if o, ok := it["options"].(string); ok && o != "" {
				name += " (" + o + ")"
			}
			unit, dec := any("pcs"), any(false)
			if pi := info[pid]; pi != nil {
				unit, dec = pi["unit"], pi["decimalStock"]
			}
			if it["unit"] != nil {
				unit, dec = it["unit"], false
			}
			returnItems = append(returnItems, gin.H{"id": it["id"], "name": name, "unit": unit, "price": it["price"], "qty": it["qty"], "returned": returned[it["id"].(string)], "decimal": dec})
		}
		var tenantInfo gin.H
		if tenant != nil {
			tenantInfo = gin.H{"name": tenant.Name, "address": tenant.Address, "phone": tenant.Phone, "receiptFooter": tenant.ReceiptFooter, "serviceLabel": tenant.ServiceName()}
		}
		var cashierName any
		if len(cashier) > 0 {
			cashierName = cashier[0]
		}
		return gin.H{"sale": sale, "items": items, "cashier": cashierName, "customer": customer, "tenant": tenantInfo, "branding": st.ReceiptBranding(u.TenantID, saleTime(sale)),
			"logo": logo, "returnItems": returnItems, "returns": returns, "ticket": ticket,
			"promos": promos,
			// Kasir: batal/retur dengan PIN supervisor (pengaturan toko).
			"pinVoid": u.Role == "CASHIER" && u.Pos.PinVoid, "supervisors": supervisors}, nil
	})
}

func saleTime(sale map[string]any) time.Time {
	if t, ok := sale["createdAt"].(core.JSTime); ok {
		return time.Time(t)
	}
	return core.Now()
}

func toF(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	}
	return 0
}
