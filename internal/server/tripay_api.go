package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// tripayNotify: callback Tripay. Tanda tangan diperiksa atas body mentah, lalu status tetap ditanyakan ulang ke
// Tripay; isi callback hanya dipakai untuk tahu tagihan mana yang dicek. Tripay mengharapkan {"success": true}.
func (s *Server) tripayNotify(c *gin.Context) {
	fail := func(status int) { c.JSON(status, gin.H{"success": false}) }
	cfg := core.Tripay()
	if cfg == nil {
		fail(503)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
	if err != nil {
		fail(400)
		return
	}
	if !core.ValidTripayCallback(cfg, raw, c.GetHeader("X-Callback-Signature")) {
		fail(403)
		return
	}
	done := func() { c.JSON(200, gin.H{"success": true}) }
	if ev := c.GetHeader("X-Callback-Event"); ev != "" && ev != "payment_status" {
		done()
		return
	}
	var cb struct {
		Reference   string `json:"reference"`
		MerchantRef string `json:"merchant_ref"`
	}
	if json.Unmarshal(raw, &cb) != nil {
		fail(400)
		return
	}
	ref, trx := strings.TrimSpace(cb.MerchantRef), strings.TrimSpace(cb.Reference)
	if ref == "" || trx == "" || len(ref) > 100 || len(trx) > 100 {
		done() // callback uji dari dashboard atau transaksi di luar ARVEPoS
		return
	}
	if b := s.store.Bill(ref); b == nil || b.Gateway != core.GatewayTripay {
		done()
		return
	}
	if ok, _ := s.limit.Hit("tripay:notify:"+ref, 30, time.Minute); !ok {
		fail(429)
		return
	}
	var result string
	if strings.HasPrefix(ref, core.DepositPrefix) {
		result = s.store.SettleDepositTopup(ref, trx)
	} else {
		result = s.store.SettlePayment(ref, trx)
	}
	if result == "ERROR" {
		fail(502)
		return
	}
	if result == "PAID" {
		if p := s.store.PaymentTenant(ref); p != "" {
			s.publish(p, "payment")
		}
	}
	done()
}

type payGroup struct {
	Name     string
	Channels []core.TripayChannel
}

type payView struct {
	Brand, Product, Amount, Message, Error, Back string
	Groups                                       []payGroup
}

var payTmpl = template.Must(template.New("bayar").Parse(`<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex"><title>Pembayaran · {{.Brand}}</title>
<style>
:root{color-scheme:light dark}
body{font-family:system-ui,sans-serif;margin:0;padding:24px 16px;line-height:1.5}
main{max-width:420px;margin:0 auto}
h1{font-size:1.25rem;margin:0 0 4px}
h2{font-size:.85rem;margin:20px 0 8px;opacity:.7}
.total{font-size:1.75rem;font-weight:800;margin:8px 0}
button{display:block;width:100%;text-align:left;font:inherit;font-weight:600;padding:12px 14px;margin:0 0 8px;border:1px solid #8886;border-radius:10px;background:transparent;color:inherit;cursor:pointer}
.err{border:1px solid #c33;border-radius:10px;padding:10px 12px}
.muted{opacity:.7;font-size:.85rem}
a{color:inherit}
</style></head><body><main>
<h1>{{.Brand}}</h1>
{{if .Product}}<p class="muted">{{.Product}}</p><p class="total">{{.Amount}}</p>{{end}}
{{if .Error}}<p class="err" role="alert">{{.Error}}</p>{{end}}
{{if .Message}}<p>{{.Message}}</p>{{end}}
{{if .Groups}}<form method="post">
<p>Pilih metode pembayaran:</p>
{{range .Groups}}{{if .Name}}<h2>{{.Name}}</h2>{{end}}{{range .Channels}}<button type="submit" name="method" value="{{.Code}}">{{.Name}}</button>{{end}}{{end}}
</form>
<p class="muted">Metode tidak bisa diganti setelah dipilih. Untuk ganti metode, buat tagihan baru.</p>{{end}}
{{if .Back}}<p><a href="{{.Back}}">Kembali</a></p>{{end}}
</main></body></html>`))

func (s *Server) renderPay(c *gin.Context, status int, v payView) {
	v.Brand = s.store.Brand().Name
	var out bytes.Buffer
	if err := payTmpl.Execute(&out, v); err != nil {
		c.String(500, "Halaman pembayaran gagal dibuat.")
		return
	}
	c.Data(status, "text/html; charset=utf-8", out.Bytes())
}

// payHeaders: CSP halaman bayar. form-action juga berlaku untuk pengalihan setelah kirim formulir, jadi alamat
// Tripay harus diizinkan.
func payHeaders(c *gin.Context) {
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self' https://tripay.co.id; base-uri 'none'; frame-ancestors 'none'")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Robots-Tag", "noindex")
}

// payBill: tagihan Tripay yang masih menunggu pilihan metode; selain itu halaman/pengalihan yang sesuai sudah dikirim.
func (s *Server) payBill(c *gin.Context) *core.PayBill {
	payHeaders(c)
	if ok, _ := s.limit.Hit("bayar:"+clientIP(c), 60, time.Minute); !ok {
		s.renderPay(c, 429, payView{Error: "Terlalu banyak permintaan. Coba lagi sebentar lagi."})
		return nil
	}
	id := c.Param("id")
	var b *core.PayBill
	if len(id) <= 100 {
		b = s.store.Bill(id)
	}
	if b == nil || b.Gateway != core.GatewayTripay {
		s.renderPay(c, 404, payView{Error: "Tagihan tidak ditemukan."})
		return nil
	}
	v := payView{Product: b.Product, Amount: core.FormatRupiah(float64(b.Amount)), Back: b.ReturnPath}
	switch {
	case b.Status == "PAID":
		v.Message = "Tagihan ini sudah lunas."
	case b.Status != "PENDING":
		v.Message = "Tagihan ini sudah kedaluwarsa. Buat tagihan baru."
	case b.Reference != "" && strings.HasPrefix(b.PaymentURL, "https://"):
		c.Redirect(303, b.PaymentURL)
		return nil
	default:
		return b
	}
	s.renderPay(c, 200, v)
	return nil
}

func (s *Server) renderPayChoices(c *gin.Context, b *core.PayBill, errMsg string) {
	v := payView{Product: b.Product, Amount: core.FormatRupiah(float64(b.Amount)), Back: b.ReturnPath, Error: errMsg}
	var channels []core.TripayChannel
	cfg := core.Tripay()
	err := error(core.TripayError("Pembayaran online belum dikonfigurasi. Hubungi penyedia layanan."))
	if cfg != nil {
		channels, err = core.TripayChannels(cfg, b.Amount)
	}
	switch {
	case err != nil:
		v.Error = err.Error()
	case len(channels) == 0:
		v.Error = "Tidak ada metode pembayaran untuk nominal ini. Hubungi penyedia layanan."
	}
	for _, ch := range channels {
		i := 0
		for i < len(v.Groups) && v.Groups[i].Name != ch.Group {
			i++
		}
		if i == len(v.Groups) {
			v.Groups = append(v.Groups, payGroup{Name: ch.Group})
		}
		v.Groups[i].Channels = append(v.Groups[i].Channels, ch)
	}
	s.renderPay(c, 200, v)
}

func (s *Server) payPage(c *gin.Context) {
	if b := s.payBill(c); b != nil {
		s.renderPayChoices(c, b, "")
	}
}

func (s *Server) payPagePost(c *gin.Context) {
	b := s.payBill(c)
	if b == nil {
		return
	}
	method := c.PostForm("method")
	if ok, _ := s.limit.Hit("bayar:buat:"+b.ID, 5, time.Minute); !ok {
		s.renderPayChoices(c, b, "Terlalu banyak percobaan. Coba lagi sebentar lagi.")
		return
	}
	url, err := s.store.StartTripayPayment(b.ID, method)
	if err != nil {
		var be core.BusinessError
		msg := "Pembayaran gagal dibuat. Coba lagi."
		if errors.As(err, &be) {
			msg = be.Error()
		}
		s.renderPayChoices(c, b, msg)
		return
	}
	c.Redirect(303, url)
}
