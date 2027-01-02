package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Aksi web (padanan server action Next.js di app/actions/*): POST /api/web/action
//   { "name": "<file>.<fungsi>", "args": [ ..., {"$form": {"kunci": ["nilai", ...]}}, ... ] }
// Balasan: { "result": ... } | { "redirect": "/alamat" } | 403 { "thrown": "pesan" }.
// Wajib sesi cookie, Origin situs sendiri, dan header X-Requested-With (CSRF). Izin diperiksa di tiap aksi.

type webThrow string

func (e webThrow) Error() string { return string(e) }

type webRedirect string

func (e webRedirect) Error() string { return "redirect " + string(e) }

type webReq struct {
	U    *core.CurrentUser
	F    core.Form
	all  map[string][]string
	args []json.RawMessage
	c    *gin.Context
}

func (r *webReq) All(k string) []string { return r.all[k] }
func (r *webReq) Has(k string) bool     { _, ok := r.all[k]; return ok }

// Arg: argumen ke-i (bukan form) sebagai teks, seperti String(x).
func (r *webReq) Arg(i int) string {
	if i >= len(r.args) {
		return ""
	}
	var s string
	if json.Unmarshal(r.args[i], &s) == nil {
		return s
	}
	return strings.Trim(string(r.args[i]), `"`)
}

func (r *webReq) ArgRaw(i int) json.RawMessage {
	if i >= len(r.args) {
		return nil
	}
	return r.args[i]
}

type webAction func(s *Server, r *webReq) (any, error)

// need: padanan assertPermission (dilempar sebagai error, bukan hasil).
func need(u *core.CurrentUser, perm string, allowLocked bool) error {
	if perm != "" && !core.Can(u.Role, perm) {
		return webThrow("Kamu tidak punya izin untuk aksi ini.")
	}
	if u.Locked && !allowLocked {
		return webThrow(core.SeatLockedMessage)
	}
	return nil
}

func okOrErr(msg string, err error) (any, error) {
	if err != nil {
		var be core.BusinessError
		if errors.As(err, &be) {
			return gin.H{"error": be.Error()}, nil
		}
		return nil, err
	}
	return gin.H{"ok": msg}, nil
}

// v1: aksi yang sama dengan /api/v1/actions (hasil kosong = undefined, seperti Next.js).
func v1(name string, redirect string) webAction {
	return func(s *Server, r *webReq) (any, error) {
		ctx := core.ActionCtx{Store: s.store, User: r.U, Secret: s.secret, Limit: s.limitFn()}
		res, err := core.RunAction(ctx, name, r.F)
		if err != nil {
			var fe core.ForbiddenError
			if errors.As(err, &fe) {
				return nil, webThrow(fe.Error())
			}
			return okOrErrResult(err)
		}
		if redirect != "" {
			return nil, webRedirect(redirect)
		}
		if len(res) == 0 {
			return nil, nil
		}
		return res, nil
	}
}

func okOrErrResult(err error) (any, error) {
	var be core.BusinessError
	if errors.As(err, &be) {
		return gin.H{"error": be.Error()}, nil
	}
	return nil, err
}

func perm(p string, allowLocked bool, fn webAction) webAction {
	return func(s *Server, r *webReq) (any, error) {
		if err := need(r.U, p, allowLocked); err != nil {
			return nil, err
		}
		return fn(s, r)
	}
}

var webActions map[string]webAction

func init() {
	webActions = map[string]webAction{
		// ---------- Sama dengan /api/v1/actions ----------
		"categories.saveCategory":         v1("categories.save", ""),
		"products.saveProduct":            v1("products.save", "/products"),
		"products.deleteProduct":          v1("products.delete", ""),
		"categories.updateCategory":       v1("categories.update", ""),
		"categories.deleteCategory":       v1("categories.delete", ""),
		"uploads.getImageUploadSignature": v1("products.imageSignature", ""),
		"stock.changeStock":               v1("stock.change", ""),
		"stock.stockOpname":               v1("stock.opname", ""),
		"materials.addMaterial":           v1("materials.add", ""),
		"materials.purchaseMaterial":      v1("materials.purchase", ""),
		"materials.saveRecipe":            v1("materials.recipe", ""),
		"materials.produce":               v1("materials.produce", ""),
		"materials.recordMaterialWaste":   v1("materials.waste", ""),
		"operations.addSupplier":          v1("operations.supplier", ""),
		"operations.addExpense":           v1("operations.expense", ""),
		"users.addUser":                   v1("users.add", ""),
		"users.updateUser":                v1("users.update", ""),
		"settings.saveSettings":           v1("settings.save", ""),
		"stores.createStore":              v1("stores.create", ""),
		"customers.addCustomer":           v1("customers.add", ""),
		"options.saveOptionGroup":         v1("options.save", ""),
		"options.deleteOptionGroup":       v1("options.delete", ""),
		"notifications.markNotificationRead": func(s *Server, r *webReq) (any, error) {
			r.F = core.Form{"id": r.Arg(0)}
			return v1("notifications.read", "")(s, r)
		},

		// ---------- Tanda tangan upload Super Admin ----------
		"uploads.getBrandUploadSignature":   uploadSig("pos/brand"),
		"uploads.getLandingUploadSignature": uploadSig("pos/landing"),
		"uploads.getGuideUploadSignature":   uploadSig("pos/guide"),

		// ---------- Kasir dan transaksi ----------
		"sales.checkout": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			var raw map[string]json.RawMessage
			if json.Unmarshal(r.ArgRaw(0), &raw) != nil || raw == nil {
				return gin.H{"ok": false, "error": "Data transaksi tidak valid."}, nil
			}
			b, _ := json.Marshal(raw)
			var in core.CheckoutInput
			if json.Unmarshal(b, &in) != nil {
				return gin.H{"ok": false, "error": "Data transaksi tidak valid."}, nil
			}
			// Kasir web selalu online. Dikosongkan sesudah dibaca, karena nama kunci JSON tidak membedakan huruf besar.
			in.Offline = nil
			res, err := s.store.Checkout(r.U, in, nil)
			if err != nil {
				var be core.BusinessError
				if errors.As(err, &be) {
					return gin.H{"ok": false, "error": be.Error()}, nil
				}
				return nil, err
			}
			if !res.Replayed {
				s.afterCheckout(r.U.TenantID, res)
			}
			out := gin.H{"ok": true, "saleId": res.SaleID, "number": res.Number, "total": res.Total, "queue": res.Queue}
			if res.Replayed {
				out["replayed"] = true
			}
			return out, nil
		}),
		"sales.voidSale": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			id := r.F.Str("saleId")
			u, sup, err := s.store.WithSupervisor(r.U, webApproval(r), "membatalkan transaksi")
			if err != nil {
				return okOrErrResult(err)
			}
			if err := s.store.VoidSale(u, id); err != nil {
				return okOrErrResult(err)
			}
			if sup != "" {
				s.store.LogSupervisorApproval(r.U, id, "Batal transaksi oleh kasir disetujui "+sup)
			}
			s.publish(r.U.TenantID, "sales")
			return gin.H{"ok": "Transaksi dibatalkan"}, nil
		}),
		"sales.updateServiceInfo": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.SetServiceInfo(r.U, r.F.Str("saleId"), r.F.Str("vehiclePlate"), r.F.Str("serviceWorker")))
		}),
		"sales.updateOrderStatus": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			id, st := r.F.Str("saleId"), r.F.Str("status")
			msg, err := s.store.SetOrderStatus(r.U, id, st)
			if err == nil {
				s.afterOrderStatus(r.U.TenantID, id, st)
			}
			return okOrErr(msg, err)
		}),
		"operations.openShift": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			n := 0.0
			if v, ok := r.F.Get("openingCash"); ok {
				n = core.JSNumberString(v)
				if m := core.ZodNumIssue(n, true, 0, 1e9); m != "" {
					return gin.H{"error": m}, nil
				}
			}
			if _, err := s.store.OpenShift(r.U, n); err != nil {
				return okOrErrResult(err)
			}
			return gin.H{"ok": "Shift dibuka"}, nil
		}),
		"receivables.pay": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			n := 0.0
			if v, ok := r.F.Get("amount"); ok {
				n = core.JSNumberString(v)
			}
			left, err := s.store.PayReceivable(r.U, r.F.Str("saleId"), n, r.F.Str("method"), r.F.Str("note"))
			if err != nil {
				return okOrErrResult(err)
			}
			s.publish(r.U.TenantID, "sales")
			if left == 0 {
				return gin.H{"ok": "Pembayaran dicatat. Nota LUNAS."}, nil
			}
			return gin.H{"ok": "Pembayaran dicatat. Sisa piutang " + core.FormatRupiah(float64(left)) + "."}, nil
		}),
		"deliveries.status": perm("", false, func(s *Server, r *webReq) (any, error) {
			msg, err := s.store.SetDeliveryStatus(r.U, r.F.Str("id"), r.F.Str("to"))
			return okOrErr(msg, err)
		}),
		"deliveries.update": perm("", false, func(s *Server, r *webReq) (any, error) {
			return okOrErr("Kiriman disimpan", s.store.UpdateDelivery(r.U, r.F.Str("id"), deliveryForm(r)))
		}),
		"deliveries.start": perm("", false, func(s *Server, r *webReq) (any, error) {
			return okOrErr("Kiriman dibuat", s.store.StartDelivery(r.U, r.F.Str("saleId"), deliveryForm(r)))
		}),
		"deliveries.split": perm("", false, func(s *Server, r *webReq) (any, error) {
			send := map[string]float64{}
			for k := range r.F {
				if id, ok := strings.CutPrefix(k, "qty_"); ok {
					send[id] = core.JSNumberString(r.F.Str(k))
				}
			}
			return okOrErr("Kiriman dibagi dua. Sisanya masuk kiriman berikutnya.", s.store.SplitDelivery(r.U, r.F.Str("id"), send, r.F.Str("restDate")))
		}),
		"purchases.create": perm(core.PermStockManage, false, func(s *Server, r *webReq) (any, error) {
			var in core.PurchaseInput
			if json.Unmarshal(r.ArgRaw(0), &in) != nil {
				return gin.H{"error": "Data pembelian tidak valid."}, nil
			}
			id, number, err := s.store.CreatePurchase(r.U, in)
			if err != nil {
				return okOrErrResult(err)
			}
			s.publish(r.U.TenantID, "products")
			return gin.H{"ok": "Pembelian " + number + " tersimpan. Stok sudah bertambah.", "id": id, "number": number}, nil
		}),
		"purchases.pay": perm(core.PermStockManage, false, func(s *Server, r *webReq) (any, error) {
			n := 0.0
			if v, ok := r.F.Get("amount"); ok {
				n = core.JSNumberString(v)
			}
			left, err := s.store.PayPayable(r.U, r.F.Str("purchaseId"), n, r.F.Str("method"), r.F.Str("note"), r.F.On("fromDrawer"))
			if err != nil {
				return okOrErrResult(err)
			}
			if left == 0 {
				return gin.H{"ok": "Pembayaran dicatat. Hutang LUNAS."}, nil
			}
			return gin.H{"ok": "Pembayaran dicatat. Sisa hutang " + core.FormatRupiah(float64(left)) + "."}, nil
		}),
		"purchases.void": perm(core.PermStockManage, false, func(s *Server, r *webReq) (any, error) {
			if err := s.store.VoidPurchase(r.U, r.F.Str("purchaseId")); err != nil {
				return okOrErrResult(err)
			}
			s.publish(r.U.TenantID, "products")
			return gin.H{"ok": "Pembelian dibatalkan. Stok dikembalikan."}, nil
		}),
		"batches.add": perm(core.PermStockManage, false, func(s *Server, r *webReq) (any, error) {
			n := 0.0
			if v, ok := r.F.Get("qty"); ok {
				n = core.JSNumberString(v)
			}
			return okOrErr("Batch dicatat", s.store.AddBatch(r.U, r.F.Str("productId"), r.F.Str("batchNo"), r.F.Str("expiresAt"), n))
		}),
		"batches.dispose": perm(core.PermStockManage, false, func(s *Server, r *webReq) (any, error) {
			if err := s.store.DisposeBatch(r.U, r.F.Str("batchId"), r.F.Str("reason")); err != nil {
				return okOrErrResult(err)
			}
			s.publish(r.U.TenantID, "products")
			return gin.H{"ok": "Batch dikeluarkan dari stok."}, nil
		}),
		"operations.cashMove": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			n := 0.0
			if v, ok := r.F.Get("amount"); ok {
				n = core.JSNumberString(v)
			}
			return okOrErr(s.store.AddCashMovement(r.U, r.F.Str("type"), n, r.F.Str("note")))
		}),
		"operations.closeShift": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			id, ok := r.F.Get("shiftId")
			if !ok {
				return gin.H{"error": "Invalid input: expected string, received undefined"}, nil
			}
			if id == "" {
				return gin.H{"error": "Too small: expected string to have >=1 characters"}, nil
			}
			n := math.NaN()
			if v, ok := r.F.Get("closingCash"); ok {
				n = core.JSNumberString(v)
			}
			if m := core.ZodNumIssue(n, true, 0, 1e9); m != "" {
				return gin.H{"error": m}, nil
			}
			var note *string
			if v, ok := r.F.Get("note"); ok {
				v = strings.TrimSpace(v)
				if core.JSLen(v) > 200 {
					return gin.H{"error": "Too big: expected string to have <=200 characters"}, nil
				}
				note = &v
			}
			if _, _, err := s.store.CloseShift(r.U, &id, n, note); err != nil {
				return okOrErrResult(err)
			}
			return gin.H{"ok": "Shift ditutup"}, nil
		}),
		"operations.returnSale": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			req := map[string]float64{}
			for k, v := range r.F {
				if strings.HasPrefix(k, "qty_") {
					n := core.JSNumberString(v)
					if math.IsNaN(n) {
						n = 0
					}
					req[k[4:]] = n
				}
			}
			u, sup, err := s.store.WithSupervisor(r.U, webApproval(r), "retur")
			if err != nil {
				return okOrErrResult(err)
			}
			if _, _, err := s.store.ReturnSale(u, r.F.Str("saleId"), req, r.F.Str("reason")); err != nil {
				return okOrErrResult(err)
			}
			if sup != "" {
				s.store.LogSupervisorApproval(r.U, r.F.Str("saleId"), "Retur oleh kasir disetujui "+sup)
			}
			s.publish(r.U.TenantID, "sales")
			return gin.H{"ok": "Retur dicatat"}, nil
		}),
		"wa.sendReceiptWa": perm(core.PermSalesView, false, func(s *Server, r *webReq) (any, error) {
			sent, msg, link, err := s.store.SendReceiptWa(r.U, r.Arg(0), r.Arg(1))
			if err != nil {
				return okOrErrResult(err)
			}
			if sent {
				return gin.H{"ok": msg}, nil
			}
			return gin.H{"link": link}, nil
		}),

		// ---------- Antrean ----------
		"queue.takeTicket": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			opt := func(k string) *string {
				v := strings.TrimSpace(r.F.Str(k))
				if v == "" {
					return nil
				}
				return &v
			}
			in := core.TicketInput{CustomerName: opt("customerName"), Phone: opt("phone"), Note: opt("note"), VehiclePlate: opt("vehiclePlate"),
				Staff: opt("staff"), Service: opt("service"), Kiosk: r.F.Str("kiosk") == "1"}
			for _, x := range []struct {
				p   *string
				k   string
				max int
			}{{in.CustomerName, "customerName", 60}, {in.Phone, "phone", 20}, {in.Note, "note", 200}, {in.VehiclePlate, "vehiclePlate", 15}, {in.Staff, "staff", 40}, {in.Service, "service", 40}} {
				if x.p != nil && core.JSLen(*x.p) > x.max {
					return gin.H{"error": "Too big: expected string to have <=" + itoa(x.max) + " characters"}, nil
				}
			}
			t, tenant, err := s.store.TakeTicket(r.U, in)
			if err != nil {
				return okOrErrResult(err)
			}
			s.afterTicketCreated(tenant, t)
			label := core.TicketLabel(t.Prefix, t.Number)
			return gin.H{"ok": "Nomor " + label + " dibuat", "ticket": gin.H{"id": t.ID, "label": label, "token": t.PublicToken}}, nil
		}),
		"queue.ticketAction": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			before, t, tenant, msg, err := s.store.SetTicket(r.U, r.F.Str("id"), r.F.Str("action"), strings.TrimSpace(r.F.Str("counter")), strings.TrimSpace(r.F.Str("staff")))
			if err != nil {
				return okOrErrResult(err)
			}
			s.afterTicketStatus(tenant, before, t)
			return gin.H{"ok": msg}, nil
		}),
		"queue.callNext": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			before, t, tenant, msg, err := s.store.CallNext(r.U, strings.TrimSpace(r.F.Str("counter")), strings.TrimSpace(r.F.Str("staff")), strings.TrimSpace(r.F.Str("service")))
			if err != nil {
				return okOrErrResult(err)
			}
			s.afterTicketStatus(tenant, before, t)
			return gin.H{"ok": msg}, nil
		}),
		"queue.saveQueueSettings": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			numOr := func(k string, d float64) any {
				v := strings.TrimSpace(r.F.Str(k))
				if v == "" {
					return d
				}
				return core.JSNumberString(v)
			}
			names, prefixes, counters := r.All("svcName"), r.All("svcPrefix"), r.All("svcCounters")
			services := []any{}
			for i, n := range names {
				n = strings.TrimSpace(n)
				if n == "" {
					continue
				}
				p, cs := "", ""
				if i < len(prefixes) {
					p = strings.TrimSpace(prefixes[i])
				}
				if i < len(counters) {
					cs = counters[i]
				}
				services = append(services, map[string]any{"name": n, "prefix": p, "counters": core.QueueList(cs)})
				if len(services) == 12 {
					break
				}
			}
			in := map[string]any{"enabled": r.F.On("enabled"), "online": r.F.On("online"), "fromSales": r.F.On("fromSales"), "prefix": strings.TrimSpace(r.F.Str("prefix")),
				"counters": core.QueueList(strings.TrimSpace(r.F.Str("counters"))), "staff": core.QueueList(strings.TrimSpace(r.F.Str("staff"))),
				"notifyAhead": numOr("notifyAhead", 0), "onlineDailyLimit": numOr("onlineDailyLimit", 200), "services": services}
			msg, err := s.store.SaveQueueSettings(r.U, in)
			if err == nil {
				s.publish(r.U.TenantID, "queue")
			}
			return okOrErr(msg, err)
		}),
		"queue.resetQueueKey": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.ResetQueueKey(r.U))
		}),

		// ---------- Pengaturan toko ----------
		"settings.saveFeatures": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.SaveFeatures(r.U, r.F))
		}),
		"settings.clearSampleData": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.ClearSampleData(r.U))
		}),
		"settings.saveReceiptLogo": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.SaveReceiptLogo(r.U, r.F))
		}),
		"api-tokens.revokeApiToken": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			s.store.RevokeAPIToken(r.U, r.F.Str("tokenId"))
			return nil, nil
		}),
		"billing.startCheckout": perm(core.PermSettingsManage, true, func(s *Server, r *webReq) (any, error) {
			in := core.CheckoutReq{Plan: r.F.Str("plan"), Months: int(core.JSNumberString(r.F.Str("months")))}
			if m := core.JSNumberString(r.F.Str("months")); m != math.Trunc(m) || math.IsNaN(m) {
				in.Months = -1
			}
			if v, ok := r.F.Get("branches"); ok {
				n := core.JSNumberString(v)
				b := int(n)
				if n != math.Trunc(n) || math.IsNaN(n) {
					b = -1
				}
				in.Branches = &b
			}
			_, url, _, err := s.store.CreateCheckout(r.U, in, s.limitFn())
			if err != nil {
				return okOrErrResult(err)
			}
			return nil, webRedirect(url)
		}),
		"billing.checkPaymentNow": perm(core.PermSettingsManage, true, func(s *Server, r *webReq) (any, error) {
			s.store.PaymentStatus(r.U, r.F.Str("paymentId"), s.limitFn())
			s.publish(r.U.TenantID, "payment")
			return nil, nil
		}),

		// ---------- Catatan ----------
		"notes.saveNote": func(s *Server, r *webReq) (any, error) {
			id := strings.TrimSpace(r.F.Str("id"))
			t, b := r.F.Str("title"), r.F.Str("body")
			p, pin := r.F.On("isPrivate"), r.F.On("pinned")
			if _, err := s.store.SaveNote(r.U, id, core.NoteInput{Title: &t, Body: &b, IsPrivate: &p, Pinned: &pin}); err != nil {
				return okOrErrResult(err)
			}
			return nil, webRedirect("/notes?simpan=1")
		},
		"notes.deleteNote": func(s *Server, r *webReq) (any, error) {
			_ = s.store.DeleteNote(r.U, r.F.Str("id"))
			return nil, webRedirect("/notes")
		},
		"notes.togglePin": func(s *Server, r *webReq) (any, error) {
			s.store.TogglePin(r.U, r.F.Str("id"), r.F.Str("pinned") == "1")
			return nil, nil
		},
		"notifications.deleteNotification": func(s *Server, r *webReq) (any, error) {
			r.F = core.Form{"id": r.Arg(0)}
			return v1("notifications.delete", "")(s, r)
		},
		"notifications.deleteReadNotifications": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			_, err := s.store.DeleteReadNotifications(r.U)
			return nil, err
		}),
		"notifications.markAllNotificationsRead": perm(core.PermDashboardView, false, func(s *Server, r *webReq) (any, error) {
			return nil, s.store.MarkAllNotificationsRead(r.U)
		}),

		// ---------- Topup (kasir dan saldo) ----------
		"topup.submitTopup": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			var m map[string]json.RawMessage
			_ = json.Unmarshal(r.ArgRaw(0), &m)
			in := core.TopupInput{SKU: rawText(m["sku"]), CustomerNo: rawText(m["customerNo"]), ClientRef: rawText(m["clientRef"]), PaymentMethod: rawText(m["paymentMethod"])}
			if v, ok := m["paid"]; ok && string(v) != "null" {
				n := core.JSNumberString(rawText(v))
				in.Paid = &n
			}
			order, err := s.store.CreateTopupOrder(r.U, in)
			if err != nil {
				var be core.BusinessError
				if errors.As(err, &be) {
					return gin.H{"ok": false, "error": be.Error()}, nil
				}
				return nil, err
			}
			return gin.H{"ok": true, "order": order}, nil
		}),
		"topup.checkTopup": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			return s.store.RefreshTopupOrder(r.U, r.Arg(0)), nil
		}),
		"topup.startDeposit": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			_, url, err := s.store.CreateDepositTopup(r.U, core.JSNumberString(r.F.Str("amount")))
			if err != nil {
				return okOrErrResult(err)
			}
			return nil, webRedirect(url)
		}),
		"topup.checkDeposits": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			checked, paid := s.store.ReconcileDepositTopups("", core.Now())
			msg := "Tidak ada isi saldo yang menunggu."
			if paid > 0 {
				msg = itoa(paid) + " isi saldo sudah masuk."
			} else if checked > 0 {
				msg = "Pembayaran belum diterima. Coba lagi beberapa menit lagi."
			}
			return gin.H{"ok": msg}, nil
		}),
		"topup.submitWithdrawal": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.RequestWithdrawal(r.U, core.WithdrawInput{Amount: core.JSNumberString(r.F.Str("amount")), BankName: r.F.Str("bankName"),
				AccountNo: r.F.Str("accountNo"), AccountName: r.F.Str("accountName"), Note: r.F.Str("note")}))
		}),
		"topup.cancelMyWithdrawal": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.CancelWithdrawal(r.U, r.F.Str("id")))
		}),
		"topup.saveMarkup": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			by := map[string]string{}
			for k, v := range r.F {
				if strings.HasPrefix(k, "svc:") {
					by[k[4:]] = v
				}
			}
			mk := math.NaN()
			if v, ok := r.F.Get("markup"); ok {
				mk = core.JSNumberString(v)
			} else {
				mk = 0 // Number(null) = 0
			}
			return okOrErr(s.store.SaveTenantMarkup(r.U, mk, by))
		}),

		// ---------- Super Admin ----------
		"admin.setTenantPlan": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			s.store.SetTenantPlan(r.F, r.Has)
			return nil, nil
		}),
		"admin.setTenantBusinessType": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			s.store.SetTenantBusinessType(r.U, r.F.Str("tenantId"), r.F.Str("businessType"))
			return nil, nil
		}),
		"admin.setTenantTrial": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			days, ok := r.F.Get("days")
			if !ok {
				days = "x"
			}
			s.store.SetTenantTrial(r.F.Str("tenantId"), days)
			return nil, nil
		}),
		"admin.setTenantStatus": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			s.store.SetTenantStatus(r.F.Str("tenantId"), r.F.Str("status"))
			return nil, nil
		}),
		// ---------- Promo dan PIN ----------
		"promos.save": perm(core.PermProductsView, false, func(s *Server, r *webReq) (any, error) {
			f := core.Form{}
			for k, v := range r.F {
				f[k] = v
			}
			if days, ok := r.all["days"]; ok && len(days) > 1 {
				f["days"] = strings.Join(days, ",")
			}
			id, err := s.store.SavePromo(r.U, f)
			if err != nil {
				return okOrErrResult(err)
			}
			s.publish(r.U.TenantID, "promos")
			return gin.H{"ok": "Promo disimpan", "id": id}, nil
		}),
		"promos.toggle": perm(core.PermProductsView, false, func(s *Server, r *webReq) (any, error) {
			on := r.F.Str("active") == "on" || r.F.Str("active") == "1" || r.F.Str("active") == "true"
			if err := s.store.SetPromoActive(r.U, r.F.Str("id"), on); err != nil {
				return okOrErrResult(err)
			}
			s.publish(r.U.TenantID, "promos")
			if on {
				return gin.H{"ok": "Promo diaktifkan"}, nil
			}
			return gin.H{"ok": "Promo dimatikan"}, nil
		}),
		"promos.delete": perm(core.PermProductsView, false, func(s *Server, r *webReq) (any, error) {
			if err := s.store.DeletePromo(r.U, r.F.Str("id")); err != nil {
				return okOrErrResult(err)
			}
			s.publish(r.U.TenantID, "promos")
			return gin.H{"ok": "Promo dihapus"}, nil
		}),
		"settings.savePos": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			if _, err := s.store.SavePosSettings(r.U.TenantID, r.F); err != nil {
				return okOrErrResult(err)
			}
			s.publish(r.U.TenantID, "settings")
			return gin.H{"ok": "Pengaturan kasir disimpan"}, nil
		}),
		"profile.setPin": perm("", false, func(s *Server, r *webReq) (any, error) {
			if err := s.store.SetMyPin(r.U, r.F.Str("password"), r.F.Str("pin")); err != nil {
				return okOrErrResult(err)
			}
			if r.F.Str("pin") == "" {
				return gin.H{"ok": "PIN dihapus"}, nil
			}
			return gin.H{"ok": "PIN disimpan"}, nil
		}),
		// pin.verify: periksa PIN supervisor untuk aksi di kasir web yang tidak tercatat di server (hapus barang).
		"pin.verify": perm(core.PermPosUse, false, func(s *Server, r *webReq) (any, error) {
			if _, err := s.store.CheckApproval(r.U.TenantID, webApproval(r), false); err != nil {
				return okOrErrResult(err)
			}
			return gin.H{"ok": "PIN benar"}, nil
		}),
		"admin.saveTrialDays": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			if err := s.store.SetTrialDays(r.F.Str("days")); err != nil {
				return nil, err
			}
			return okOrErr("Lama trial disimpan. Berlaku untuk usaha yang mendaftar sesudah ini.", nil)
		}),
		"admin.savePlayPurchaseInfo": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			on := r.F.On("enabled")
			msg := "Info pembelian di aplikasi Play Store dimatikan. Aplikasi kembali netral saat dibuka berikutnya."
			if on {
				msg = "Info pembelian di aplikasi Play Store dinyalakan."
			}
			return okOrErr(msg, s.store.SetPlayPurchaseInfo(on))
		}),
		"admin.savePlayBilling": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			plans, err := s.store.ListPlans(false)
			if err != nil {
				return nil, err
			}
			ids := map[string]string{}
			for _, pl := range plans {
				if k := "productId_" + pl.Code; !pl.IsFree && r.Has(k) {
					ids[pl.Code] = r.F.Str(k)
				}
			}
			if err := s.store.SetPlayProductIDs(ids); err != nil {
				return gin.H{"error": err.Error()}, nil
			}
			on := r.F.On("enabled")
			msg := "Penjualan paket di aplikasi Play Store dimatikan."
			if on {
				msg = "Penjualan paket di aplikasi Play Store dinyalakan."
			}
			return okOrErr(msg, s.store.SetPlayBillingOn(on))
		}),
		"admin.saveBeta": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr("Pengaturan uji coba disimpan", s.store.SaveBetaConfig(r.F.On("enabled"), r.F.Str("link"), r.F.Str("group")))
		}),
		"admin.removeBetaTester": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr("Email dihapus dari daftar", s.store.RemoveBetaTester(r.F.Str("id")))
		}),
		"beta.join": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			if !r.F.On("consent") {
				return gin.H{"error": "Centang persetujuan dulu."}, nil
			}
			return okOrErr("Email didaftarkan sebagai penguji", s.store.JoinBeta(r.U, r.F.Str("email")))
		}),
		"beta.leave": perm(core.PermSettingsManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr("Email ditarik dari daftar penguji", s.store.LeaveBeta(r.U, r.F.Str("email")))
		}),
		"admin.saveBrand": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.SaveBrand(r.F.Str("brandName"), r.F.Str("logoUrl")))
		}),
		"admin.checkPaymentAction": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			res, msg := s.store.DiagnosePayment(r.F.Str("paymentId"))
			if res == "PAID" {
				return gin.H{"ok": msg}, nil
			}
			return gin.H{"error": msg}, nil
		}),
		"admin.markPaymentPaidAction": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			msg, err := s.store.MarkPaymentPaid(r.U, r.F.Str("paymentId"), r.F.Str("note"))
			if err == nil {
				if p := s.store.PaymentTenant(r.F.Str("paymentId")); p != "" {
					s.publish(p, "payment")
				}
			}
			return okOrErr(msg, err)
		}),
		"notifications.sendNotification": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			opt := func(k string) *string {
				if v, ok := r.F.Get(k); ok {
					return &v
				}
				return nil
			}
			if err := s.store.SendNotification(r.U, r.F.Str("tenantId"), opt("title"), opt("message")); err != nil {
				return nil, webThrow(err.Error())
			}
			return nil, nil
		}),
		"plans.savePlan": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.SavePlan(r.U, r.F))
		}),
		"ai.saveAiSettings": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			num := func(k string, d int) int {
				n := core.JSNumberString(strings.TrimSpace(r.F.Str(k)))
				if math.IsNaN(n) || math.IsInf(n, 0) {
					return d
				}
				return int(core.JSRound(n))
			}
			name := strings.TrimSpace(r.F.Str("assistantName"))
			if name == "" {
				name = "Asisten"
			}
			a := core.AISettings{Enabled: r.F.On("enabled"), FreeTopics: r.F.On("freeTopics"), DailyFree: num("dailyFree", 30), DailyPaid: num("dailyPaid", 150),
				DailyPublic: num("dailyPublic", 30), AssistantName: name, ExtraInfo: r.F.Str("extraInfo")}
			if err := s.store.SetAISettings(a); err != nil {
				return okOrErrResult(err)
			}
			return gin.H{"ok": "Pengaturan chat AI disimpan."}, nil
		}),
		"ai.testAiAction": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			reply, ms, err := core.TestAI()
			if err != nil {
				return okOrErrResult(err)
			}
			return gin.H{"ok": "Tersambung (" + i64toa(ms) + " ms). Jawaban model: \"" + reply + "\""}, nil
		}),
		"guide.saveGuide": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			js := r.Arg(0)
			if !isJSONString(r.ArgRaw(0)) || core.JSLen(js) > 1_000_000 {
				return gin.H{"error": "Isi panduan terlalu besar."}, nil
			}
			var raw any
			if json.Unmarshal([]byte(js), &raw) != nil {
				return gin.H{"error": "Data tidak valid. Muat ulang halaman lalu coba lagi."}, nil
			}
			g, msg := core.ValidateGuide(raw, s.store.Guide())
			if msg != "" {
				return gin.H{"error": msg}, nil
			}
			if err := s.store.SetGuide(&g); err != nil {
				return nil, err
			}
			g.SeenDefaults = nil
			return gin.H{"ok": "Panduan disimpan.", "content": g}, nil
		}),
		"guide.resetGuide": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			if err := s.store.SetGuide(nil); err != nil {
				return nil, err
			}
			return gin.H{"ok": "Panduan dikembalikan ke isi bawaan.", "content": s.store.Guide()}, nil
		}),
		"landing.saveLanding": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			js := r.Arg(0)
			if !isJSONString(r.ArgRaw(0)) || core.JSLen(js) > 200_000 {
				return gin.H{"error": "Isi terlalu besar."}, nil
			}
			var raw any
			if json.Unmarshal([]byte(js), &raw) != nil {
				return gin.H{"error": "Data tidak valid. Muat ulang halaman lalu coba lagi."}, nil
			}
			c, msg := core.ValidateLanding(raw, s.store.Landing())
			if msg != "" {
				return gin.H{"error": msg}, nil
			}
			if err := s.store.SetLanding(c); err != nil {
				return nil, err
			}
			return gin.H{"ok": "Halaman utama disimpan.", "content": json.RawMessage(core.OrderedJSON(core.LandingSchema, c))}, nil
		}),
		"landing.saveContact": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			if msg := s.store.SaveContact(r.F); msg != "" {
				return gin.H{"error": msg}, nil
			}
			return gin.H{"ok": "Kontak disimpan."}, nil
		}),
		"landing.resetLanding": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			if err := s.store.SetLanding(nil); err != nil {
				return nil, err
			}
			return gin.H{"ok": "Halaman utama dikembalikan ke isi bawaan.", "content": json.RawMessage(core.OrderedJSON(core.LandingSchema, s.store.Landing()))}, nil
		}),
		"wa.connectWa": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			core.WaPost("/connect")
			return nil, nil
		}),
		"wa.logoutWa": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			core.WaPost("/logout")
			return nil, nil
		}),
		"wa.saveWaSettings": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			return nil, s.store.SetWaSettings(core.WaSettings{Trial: r.F.On("trial"), OrderDone: r.F.On("orderDone"), Receipt: r.F.On("receipt"),
				DailySummary: r.F.On("dailySummary"), Queue: r.F.On("queue")})
		}),
		"wa.testWa": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			p := r.F.Str("phone")
			phone := core.NormalizePhone(&p)
			if phone == nil {
				return gin.H{"error": "Nomor tidak valid."}, nil
			}
			text := strings.TrimSpace(r.F.Str("text"))
			if text == "" {
				text = "Tes notifikasi dari POS."
			}
			if core.WaSend(*phone, text, "") {
				return gin.H{"ok": "Pesan tes masuk antrean."}, nil
			}
			return gin.H{"error": "Gateway tidak menerima pesan. Periksa status di atas."}, nil
		}),
		"topup.saveTopupSettings": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.SaveTopupSettings(r.F))
		}),
		"topup.saveTopupProducts": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.SaveTopupProducts(r.F, r.All))
		}),
		"topup.refreshCatalogNow": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.RefreshCatalogNow())
		}),
		"topup.saveServiceInput": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			return okOrErr(s.store.SaveServiceInput(r.F))
		}),
		"topup.resolveTopup": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			d := "FAILED"
			if r.F.Str("decision") == "SUCCESS" {
				d = "SUCCESS"
			}
			return okOrErr(s.store.ResolveTopupOrder(r.U, r.F.Str("id"), d, r.F.Str("note")))
		}),
		"topup.decideWithdrawal": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			d := "REJECTED"
			if r.F.Str("decision") == "PAID" {
				d = "PAID"
			}
			return okOrErr(s.store.ProcessWithdrawal(r.U, r.F.Str("id"), d, r.F.Str("note")))
		}),
		"topup.adjustDepositAction": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			amt := 0.0
			if v, ok := r.F.Get("amount"); ok {
				amt = core.JSNumberString(v)
			}
			return okOrErr(s.store.AdjustDeposit(r.U, r.F.Str("tenantId"), amt, r.F.Str("note")))
		}),
		"topup.providerBalance": perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
			return s.store.ProviderBalance(), nil
		}),
	}
}

func i64toa(n int64) string { return itoa(int(n)) }

func isJSONString(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && t[0] == '"'
}

func uploadSig(folder string) webAction {
	return perm(core.PermPlatformManage, false, func(s *Server, r *webReq) (any, error) {
		if ok, retry := s.limit.Hit("upload:"+r.U.ID, 30, time.Minute); !ok {
			return gin.H{"ok": false, "error": waitMessage(retry)}, nil
		}
		sig, err := core.UploadSignature(s.secret, folder, core.Now())
		if err != nil {
			return gin.H{"ok": false, "error": err.Error()}, nil
		}
		return sig, nil
	})
}

// webAction: POST /api/web/action.
func (s *Server) webAction(c *gin.Context) {
	if !s.webGuard(c) {
		return
	}
	var body struct {
		Name string            `json:"name"`
		Args []json.RawMessage `json:"args"`
	}
	if !readJSON(c, &body) {
		c.JSON(400, gin.H{"thrown": "Permintaan tidak valid."})
		return
	}
	fn, ok := webActions[body.Name]
	if !ok {
		c.JSON(404, gin.H{"thrown": "Aksi tidak dikenal."})
		return
	}
	u := s.optionalUser(c)
	if u == nil {
		c.JSON(401, gin.H{"thrown": "Sesi berakhir, silakan login kembali."})
		return
	}
	if ok, retry := s.limit.Hit("web:action:"+u.ID, 120, time.Minute); !ok {
		c.Header("Retry-After", itoa(retry))
		c.JSON(429, gin.H{"thrown": "Terlalu banyak permintaan. Coba lagi sebentar lagi."})
		return
	}
	r := &webReq{U: u, F: core.Form{}, all: map[string][]string{}, c: c}
	for _, a := range body.Args {
		var wrap struct {
			Form map[string][]string `json:"$form"`
		}
		if t := bytes.TrimSpace(a); len(t) > 0 && t[0] == '{' && json.Unmarshal(t, &wrap) == nil && wrap.Form != nil {
			for k, vs := range wrap.Form {
				r.all[k] = vs
				if len(vs) > 0 {
					r.F[k] = vs[0]
				}
			}
			continue
		}
		r.args = append(r.args, a)
	}
	res, err := fn(s, r)
	if err != nil {
		var th webThrow
		var rd webRedirect
		switch {
		case errors.As(err, &rd):
			c.JSON(200, gin.H{"redirect": string(rd)})
		case errors.As(err, &th):
			c.JSON(403, gin.H{"thrown": string(th)})
		default:
			slog.Error("[web] aksi gagal", "name", body.Name, "err", err)
			c.JSON(500, gin.H{"thrown": "Aksi gagal dijalankan. Coba lagi."})
		}
		return
	}
	c.JSON(200, gin.H{"result": res})
}

// webApproval: PIN supervisor dari formulir web (field approvalBy dan approvalPin).
func webApproval(r *webReq) *core.Approval {
	by := r.F.Str("approvalBy")
	if by == "" {
		return nil
	}
	return &core.Approval{By: by, Pin: r.F.Str("approvalPin")}
}

func deliveryForm(r *webReq) core.DeliveryInput {
	return core.DeliveryInput{Date: r.F.Str("date"), Driver: r.F.Str("driver"), Recipient: r.F.Str("recipient"), Phone: r.F.Str("phone"), Address: r.F.Str("address"), Note: r.F.Str("note")}
}
