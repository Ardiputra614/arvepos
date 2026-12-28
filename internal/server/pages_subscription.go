package server

import (
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

func init() {
	// Langganan (/langganan): status paket, beli atau perpanjang, dan riwayat pembayaran.
	page("langganan", func(p *pageCtx) (any, error) {
		if err := p.requirePerm(core.PermSettingsManage); err != nil {
			return nil, err
		}
		u, s, st := p.U, p.s, p.s.store
		if p.Q("bayar") == "selesai" {
			// Paket bisa jadi aktif di sini, jadi baris toko dari pemeriksaan login tidak dipakai.
			s = s.fresh()
			st = s.store
			// Kembali dari halaman bayar: tanyakan status ke gateway sekarang, tidak menunggu callback.
			if company, _ := st.CompanyOf(u.TenantID); company != nil {
				var id string
				if s.db.QueryRow(`SELECT id FROM payments WHERE tenant_id = ? AND status = 'PENDING' ORDER BY created_at DESC LIMIT 1`, company.ID).Scan(&id) == nil {
					if ok, _ := s.limit.Hit("pay-check:"+id, 1, 15*time.Second); ok {
						st.ReconcilePayments(id, p.Now)
					}
				}
			}
		}
		t, _ := st.Tenant(u.TenantID)
		var users, products int
		var payments []map[string]any
		var subscription gin.H
		core.Par(func() { s.db.QueryRow(`SELECT count(*) FROM users WHERE tenant_id = ?`, u.TenantID).Scan(&users) },
			func() {
				s.db.QueryRow(`SELECT count(*) FROM products WHERE tenant_id = ? AND deleted_at IS NULL`, u.TenantID).Scan(&products)
			},
			func() { subscription = s.subscriptionData(u.TenantID, true, p.Now) }, func() {
				payments = st.Rows([]string{"id:s", "plan:s", "months:n", "amount:n", "status:s", "createdAt:t", "paymentUrl:s"},
					`SELECT id, plan, months, amount, status, created_at, payment_url FROM payments WHERE tenant_id = ? ORDER BY created_at DESC LIMIT 10`, u.TenantID)
			})
		for _, pay := range payments {
			// Tagihan lewat batas bayar ditampilkan kedaluwarsa (tanpa tautan bayar), walau job belum menandainya.
			if created, ok := pay["createdAt"].(core.JSTime); ok {
				if st := core.EffectivePaymentStatus(pay["status"].(string), time.Time(created), p.Now); st != pay["status"] {
					pay["status"], pay["paymentUrl"] = st, nil
				} else if st == "PENDING" {
					pay["expiresAt"] = core.JSTime(core.PaymentExpiresAt(time.Time(created)))
				}
			}
			pay["planName"] = pay["plan"]
			if pl, _ := st.PlanByCode(pay["plan"].(string)); pl != nil {
				pay["planName"] = pl.Name
			}
		}
		return gin.H{
			"isBranch":  t != nil && t.ParentTenantID != nil,
			"userCount": users, "productCount": products, "payments": payments, "subscription": subscription,
		}, nil
	})
}
