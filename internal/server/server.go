// Package server: HTTP server POS (Gin). Rute API /api/v1 sama persis dengan versi Next.js (docs/API.md),
// jadi aplikasi HP yang sudah terpasang tetap jalan tanpa diubah.
package server

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
	"posgo/internal/db"
)

type Server struct {
	db     *sql.DB
	store  *core.Store
	limit  *limiter
	hub    *hub
	secret string
	dbPath string
}

func New(d *sql.DB, dbPath string) *Server {
	lim := newLimiter()
	st := &core.Store{DB: d, Limit: func(key string, max int, window time.Duration) (bool, int) { return lim.Hit(key, max, window) }}
	h := newHub()
	st.Publish = h.publish
	return &Server{db: d, store: st, limit: lim, hub: h, secret: os.Getenv("SESSION_SECRET"), dbPath: dbPath}
}

func (s *Server) Handler() http.Handler {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(securityHeaders)

	r.GET("/api/health", s.health)
	// /healthz: alamat cek kesehatan bawaan ARVEDEPLOY. Dulu terjawab 200 oleh halaman web; sekarang alamat yang
	// tidak dikenal dijawab 404, jadi dibuat eksplisit supaya deploy tidak gagal di tahap cek.
	r.GET("/healthz", s.health)
	r.HEAD("/healthz", s.health)

	v1 := r.Group("/api/v1")
	v1.POST("/auth/login", s.apiLogin)
	v1.GET("/auth/register", s.apiRegisterInfo)
	// Wilayah Indonesia untuk alamat toko (publik, dipakai form daftar): ?parent= kosong/provinsi/kabupaten.
	regions := func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=86400")
		c.JSON(200, gin.H{"items": core.Regions(strings.TrimSpace(c.Query("parent")))})
	}
	v1.GET("/regions", regions)
	r.GET("/api/regions", regions)
	v1.POST("/auth/register", s.apiRegister)
	v1.POST("/auth/logout", s.apiLogout)
	v1.POST("/auth/switch", s.apiSwitch)
	v1.GET("/auth/pin-users", s.apiPinUsers)
	v1.POST("/auth/pin-switch", s.apiPinSwitch)
	v1.GET("/promos", s.apiPromos)
	v1.GET("/me", s.apiMe)
	v1.GET("/contact", func(c *gin.Context) {
		// Kontak platform untuk aplikasi HP (tanpa login: tampil juga di layar masuk).
		c.Header("Cache-Control", "public, max-age=300")
		c.JSON(200, gin.H{"brand": s.store.Brand().Name, "contact": s.store.PlatformContact()})
	})
	v1.GET("/push/config", s.apiPushConfig)
	v1.GET("/push/devices", s.apiPushDeviceGet)
	v1.POST("/push/devices", s.apiPushDeviceSave)
	v1.PATCH("/push/devices", s.apiPushDeviceSave)
	v1.DELETE("/push/devices", s.apiPushDeviceDelete)
	v1.POST("/push/test", s.apiPushTest)
	r.GET("/api/admin/push", s.adminPushGet)
	r.POST("/api/admin/push", s.adminPushSave)
	r.PATCH("/api/admin/push", s.adminPushSave)
	r.DELETE("/api/admin/push", s.adminPushDelete)
	r.POST("/api/admin/push/test", s.adminPushTest)
	v1.GET("/products", s.apiProducts)
	v1.GET("/categories", s.apiCategories)
	v1.GET("/options", s.apiOptions)
	v1.GET("/customers", s.apiCustomers)
	v1.POST("/customers", s.apiCreateCustomer)
	v1.GET("/sales", s.apiSalesList)
	v1.POST("/sales", s.apiCheckout)
	v1.POST("/sales/with-units", s.apiCheckout)
	v1.GET("/sales/:id", s.apiSaleDetail)
	v1.GET("/sales/:id/receipt", s.apiSaleReceipt)
	v1.POST("/stores/:id/active", s.apiStoreActive)
	v1.POST("/sales/:id/void", s.apiSaleVoid)
	v1.POST("/sales/:id/returns", s.apiSaleReturn)
	v1.POST("/sales/:id/order-status", s.apiOrderStatus)
	v1.POST("/sales/:id/service-info", s.apiServiceInfo)
	v1.GET("/shifts/current", s.apiShiftCurrent)
	v1.POST("/shifts/open", s.apiShiftOpen)
	v1.POST("/shifts/close", s.apiShiftClose)
	v1.POST("/shifts/cash", s.apiShiftCash)
	v1.GET("/shifts/:id/report", s.apiShiftReport)
	v1.GET("/receivables", s.apiReceivables)
	v1.GET("/receivables/:saleId", s.apiReceivablePayments)
	v1.POST("/receivables/:saleId/pay", s.apiReceivablePay)
	v1.GET("/purchases", s.apiPurchases)
	v1.POST("/purchases", s.apiPurchaseCreate)
	v1.GET("/purchases/:id", s.apiPurchase)
	v1.POST("/purchases/:id/void", s.apiPurchaseVoid)
	v1.POST("/batches", s.apiBatchAdd)
	v1.POST("/purchases/:id/pay", s.apiPurchasePay)
	v1.GET("/batches", s.apiBatches)
	v1.POST("/batches/:id/dispose", s.apiBatchDispose)
	v1.GET("/rx", s.apiRx)
	v1.GET("/rx-products", s.apiRxProducts)
	v1.POST("/stock/adjustments", s.apiStockAdjust)
	v1.POST("/stock/adjustments/offline", s.apiStockAdjust)
	v1.GET("/dashboard", s.apiDashboard)
	v1.GET("/data/:screen", s.apiDataScreen)
	v1.GET("/events", s.apiEvents)
	v1.GET("/billing", s.apiBilling)
	v1.POST("/billing/checkout", s.apiBillingCheckout)
	v1.GET("/billing/payments/:id", s.apiPaymentStatus)
	v1.GET("/auth/devices", s.apiDevices)
	v1.DELETE("/auth/devices/:id", s.apiDeviceRevoke)
	v1.POST("/sales/:id/send-receipt", s.apiSendReceipt)
	v1.GET("/topup/catalog", s.apiTopupCatalog)
	v1.GET("/topup/orders", s.apiTopupHistory)
	v1.POST("/topup/orders", s.apiTopupCreate)
	v1.GET("/topup/orders/:id", s.apiTopupOrder)
	r.POST("/api/ipaymu/notify", s.ipaymuNotify)
	r.POST("/api/tripay/notify", s.tripayNotify)
	// Halaman pilih metode Tripay; ID tagihan (UUID) sebagai tautan rahasia, jadi bisa dibuka dari aplikasi tanpa login.
	r.GET("/bayar/:id", s.payPage)
	r.POST("/bayar/:id", s.payPagePost)
	r.GET("/robots.txt", s.robotsTxt)
	// Tautan pendek di email/WhatsApp pengingat: halaman paket langganan (login dulu bila perlu).
	r.GET("/langganan", func(c *gin.Context) { c.Redirect(302, "/settings?langganan=1#langganan") })
	r.GET("/sitemap.xml", s.sitemapXML)
	web := r.Group("/api/web")
	web.POST("/login", s.webLogin)
	web.POST("/logout", s.webLogout)
	web.POST("/register", s.webRegister)
	web.POST("/forgot-password", s.webForgot)
	web.POST("/reset-password", s.webReset)
	web.POST("/resend-verification", s.webResendVerify)
	web.POST("/verify-email", s.webVerifyEmail)
	web.POST("/switch", s.webSwitch)
	web.POST("/password", s.webChangePassword)
	web.POST("/account/delete-request", s.webAccountDeleteRequest)
	web.GET("/session", s.webSession)
	web.POST("/action", s.webAction)
	web.GET("/page/*name", s.webPage)
	web.GET("/admin/sosmed/status", s.socialStatus)
	web.GET("/admin/sosmed/channels", s.socialChannels)
	web.POST("/admin/sosmed/signature", s.socialSignature)
	web.POST("/admin/sosmed/draft", s.socialDraft)
	r.POST("/api/topup/vip-callback", s.vipCallback)
	v1.GET("/app/page/:name", s.appPage)
	v1.POST("/app/action/:name", s.appAction)
	v1.POST("/me/password", s.appChangePassword)
	v1.POST("/account/delete-request", s.apiAccountDeleteRequest)
	v1.POST("/actions/:name", s.apiAction)
	v1.GET("/notes", s.apiNotesList)
	v1.POST("/notes", s.apiNoteCreate)
	v1.GET("/notes/:id", s.apiNoteGet)
	v1.PATCH("/notes/:id", s.apiNotePatch)
	v1.DELETE("/notes/:id", s.apiNoteDelete)
	v1.GET("/queue", s.apiQueueBoard)
	v1.POST("/queue", s.apiQueueTake)
	v1.POST("/queue/next", s.apiQueueNext)
	v1.POST("/queue/:id", s.apiQueueSet)
	v1.GET("/queue/:id/ticket", s.apiQueueTicketPrint)
	v1.GET("/reports/sales", s.apiReportSales)
	v1.GET("/ai/chat", s.apiAIChatGet)
	v1.POST("/ai/chat", s.apiAIChatPost)
	r.GET("/api/ai/chat", s.webAIChatGet)
	r.POST("/api/ai/chat", s.webAIChatPost)
	r.GET("/api/queue/:key", s.publicQueueBoard)
	r.POST("/api/queue/:key/take", s.publicQueueTake)
	r.GET("/api/queue/:key/events", s.publicQueueEvents)
	r.GET("/api/queue/tiket/:token", s.publicQueueTicket)
	r.POST("/api/queue/tiket/:token/cancel", s.publicQueueCancel)
	r.GET("/api/queue/tiket/:token/events", s.publicTicketEvents)
	r.POST("/api/uploads/image", s.uploadImage)
	r.GET("/media/*path", s.mediaFile)
	r.GET("/api/receipt/:saleId", s.webReceipt)
	r.GET("/api/shift-report/:id", s.webShiftReport)
	r.GET("/api/pos/orders", s.webActiveOrders)
	r.GET("/api/export/:kind", s.webExport)
	r.GET("/unduh/android", s.downloadAndroid)
	r.GET("/unduh/cetak-windows", s.downloadPrintHelper)

	r.NoRoute(s.spa)
	return r
}

func sizeOf(f string) int64 {
	st, err := os.Stat(f)
	if err != nil {
		return 0
	}
	return st.Size()
}

// health: untuk pemantauan; tanpa login, tanpa path atau data toko.
func (s *Server) health(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var one int
	if err := s.db.QueryRowContext(c.Request.Context(), `select 1`).Scan(&one); err != nil {
		c.JSON(503, gin.H{"status": "error", "database": "error"})
		return
	}
	if db.IsPostgres(s.db) {
		c.JSON(200, gin.H{"status": "ok", "database": "ok", "backend": "postgresql", "warnings": []string{}})
		return
	}
	file := filepath.Clean(s.dbPath)
	wal := sizeOf(file + "-wal")
	warnings := []string{}
	if wal > 256*1024*1024 {
		warnings = append(warnings, "wal_besar")
	}
	status := "ok"
	if len(warnings) > 0 {
		status = "warn"
	}
	c.JSON(200, gin.H{"status": status, "database": "ok", "dbBytes": sizeOf(file), "walBytes": wal, "warnings": warnings})
}
