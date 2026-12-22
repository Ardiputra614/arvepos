package server

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"html/template"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Halaman bayar /bayar/{id} untuk tagihan Tripay: pilih metode, lalu nomor VA/kode bayar atau QRIS.
// Halaman dibuat server tanpa React; satu-satunya skrip adalah tombol "Salin" (diizinkan lewat nonce).

// payChip: logo metode bila ada, selain itu tanda singkat berwarna.
type payChip struct {
	Label string
	Color template.CSS
	Logo  string
}

type payOption struct {
	Code, Name, Title string
	Chip              payChip
}

type payGroup struct {
	Name    string
	Options []payOption
}

type payView struct {
	Brand, Logo, Product, Amount string
	Due, Message, Error, Notice  string
	Back, Done, Nonce            string
	Auto                         string // apa yang terjadi otomatis setelah dibayar
	Paid                         bool
	// Pilih metode
	QRIS   *payOption
	Groups []payGroup
	// Cara bayar
	Pay                  *core.PayInfo
	Chip                 payChip
	CodeText, AmountText string
	FeeText              string
	Late                 bool // batas bayar metode ini sudah lewat
}

// payChips: tanda singkat dan warna tiap metode.
var payChips = map[string]struct {
	label string
	color template.CSS
}{
	"BCAVA": {"BCA", "#1f4e9c"}, "BNIVA": {"BNI", "#c2560f"}, "BRIVA": {"BRI", "#1d5fa8"}, "MANDIRIVA": {"MDR", "#173a70"},
	"PERMATAVA": {"PMT", "#2f7d4f"}, "BSIVA": {"BSI", "#00766c"}, "CIMBVA": {"CIMB", "#8b1a1a"}, "MUAMALATVA": {"BMI", "#4b2a85"},
	"OCBCVA": {"OCBC", "#b3261e"}, "DANAMONVA": {"DNM", "#b85c00"}, "OTHERBANKVA": {"BANK", "#44546a"}, "BCASVA": {"BCAS", "#146c5f"},
	"JATIMVA": {"JTM", "#a12622"}, "ALFAMART": {"ALFA", "#c4302b"}, "ALFAMIDI": {"MIDI", "#b02a37"}, "INDOMARET": {"INDO", "#1c56a5"},
	"OVO": {"OVO", "#4c2a86"}, "DANA": {"DANA", "#0f74bd"}, "SHOPEEPAY": {"SPAY", "#c9431f"},
}

var payCode = regexp.MustCompile(`^[A-Z0-9_]{1,32}$`)

// ownLogo: logo pengganti dari web/public/metode-bayar/{KODE}.svg|png|webp|jpg (ikut tertanam saat build).
func ownLogo(files fs.FS, code string) string {
	if files == nil || !payCode.MatchString(code) {
		return ""
	}
	for _, ext := range []string{".svg", ".png", ".webp", ".jpg"} {
		if _, err := fs.Stat(files, "metode-bayar/"+code+ext); err == nil {
			return "/metode-bayar/" + code + ext
		}
	}
	return ""
}

// chipFor: urutan logo: berkas sendiri, lalu logo dari Tripay, lalu tanda singkat.
func chipFor(code, icon string) payChip {
	chip := payChip{Label: strings.TrimSuffix(code, "VA"), Color: "#0b223d", Logo: icon}
	if c, ok := payChips[code]; ok {
		chip.Label, chip.Color = c.label, c.color
	} else if strings.HasPrefix(code, "QRIS") {
		chip.Label, chip.Color = "QRIS", "#111111"
	} else if len(chip.Label) > 4 {
		chip.Label = chip.Label[:4]
	}
	loadDist()
	if own := ownLogo(distFS, code); own != "" {
		chip.Logo = own
	}
	return chip
}

// payChoices: susun metode per kelompok; QRIS pertama ditampilkan paling atas.
func payChoices(channels []core.TripayChannel) (qris *payOption, groups []payGroup) {
	for _, ch := range channels {
		o := payOption{Code: ch.Code, Name: ch.Name, Title: ch.Name, Chip: chipFor(ch.Code, ch.Icon)}
		if qris == nil && strings.HasPrefix(ch.Code, "QRIS") {
			qris = &o
			continue
		}
		name := ch.Group
		switch name {
		case "Virtual Account":
			o.Title = strings.TrimSuffix(o.Title, " Virtual Account")
		case "Convenience Store":
			name = "Gerai"
		case "":
			name = "Lainnya"
		}
		i := 0
		for i < len(groups) && groups[i].Name != name {
			i++
		}
		if i == len(groups) {
			groups = append(groups, payGroup{Name: name})
		}
		groups[i].Options = append(groups[i].Options, o)
	}
	return qris, groups
}

// groupDigits: nomor VA dipecah per 4 angka supaya mudah dibaca. Kode yang bukan angka dibiarkan.
func groupDigits(code string) string {
	if _, err := strconv.ParseUint(code, 10, 64); err != nil || len(code) <= 6 {
		return code
	}
	var parts []string
	for len(code) > 4 {
		parts, code = append(parts, code[:4]), code[4:]
	}
	return strings.Join(append(parts, code), " ")
}

func (s *Server) renderPay(c *gin.Context, status int, v payView) {
	brand := s.store.Brand()
	v.Brand, v.Logo = brand.Name, "/brand/arvepos-mark.png"
	if brand.LogoURL != nil {
		v.Logo = *brand.LogoURL
	}
	v.Done, v.Auto = "Aktif", "Paket aktif"
	if strings.HasPrefix(c.Param("id"), core.DepositPrefix) {
		v.Done, v.Auto = "Saldo masuk", "Saldo bertambah"
	}
	var out bytes.Buffer
	if err := payTmpl.Execute(&out, v); err != nil {
		c.String(500, "Halaman pembayaran gagal dibuat.")
		return
	}
	c.Data(status, "text/html; charset=utf-8", out.Bytes())
}

// payHeaders: CSP halaman bayar. form-action juga berlaku untuk pengalihan setelah kirim formulir, jadi alamat
// Tripay harus diizinkan. Gambar: logo brand (bisa di CDN) dan QRIS dari Tripay.
func payHeaders(c *gin.Context) (nonce string) {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	nonce = hex.EncodeToString(raw)
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self' https:; script-src 'nonce-"+nonce+"'; form-action 'self' https://tripay.co.id; base-uri 'none'; frame-ancestors 'none'")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Robots-Tag", "noindex")
	return nonce
}

// payBase: isi halaman yang sama di semua keadaan tagihan.
func payBase(b *core.PayBill, nonce string) payView {
	v := payView{Product: b.Product, Amount: core.FormatRupiah(float64(b.Amount)), Back: b.ReturnPath, Nonce: nonce}
	v.Due = core.PayDeadline(core.PaymentExpiresAt(b.CreatedAt))
	return v
}

// payBill: tagihan Tripay yang masih menunggu pembayaran; selain itu halaman yang sesuai sudah dikirim.
func (s *Server) payBill(c *gin.Context) (*core.PayBill, string) {
	nonce := payHeaders(c)
	if ok, _ := s.limit.Hit("bayar:"+clientIP(c), 60, time.Minute); !ok {
		s.renderPay(c, 429, payView{Error: "Terlalu banyak permintaan. Coba lagi sebentar lagi."})
		return nil, ""
	}
	id := c.Param("id")
	var b *core.PayBill
	if len(id) <= 100 {
		b = s.store.Bill(id)
	}
	if b == nil || b.Gateway != core.GatewayTripay {
		s.renderPay(c, 404, payView{Error: "Tagihan tidak ditemukan."})
		return nil, ""
	}
	if b.Status == "PENDING" {
		return b, nonce
	}
	s.renderPayDone(c, b, nonce)
	return nil, ""
}

// renderPayDone: tagihan yang sudah lunas atau tidak bisa dibayar lagi.
func (s *Server) renderPayDone(c *gin.Context, b *core.PayBill, nonce string) {
	v := payBase(b, nonce)
	v.Due = ""
	if b.Status == "PAID" {
		v.Paid, v.Message = true, "Tagihan ini sudah lunas."
		if v.Back != "" {
			v.Back += "?bayar=selesai"
		}
	} else {
		v.Message = "Tagihan ini sudah kedaluwarsa. Buat tagihan baru."
	}
	s.renderPay(c, 200, v)
}

func (s *Server) renderPayChoices(c *gin.Context, b *core.PayBill, nonce, errMsg string) {
	v := payBase(b, nonce)
	v.Error = errMsg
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
	v.QRIS, v.Groups = payChoices(channels)
	s.renderPay(c, 200, v)
}

func (s *Server) renderPayInfo(c *gin.Context, b *core.PayBill, nonce, notice string) {
	v := payBase(b, nonce)
	p := b.Pay
	expires := time.Unix(p.ExpiresAt, 0)
	v.Pay, v.Chip, v.Notice = p, chipFor(p.Method, p.Icon), notice
	v.CodeText, v.AmountText = groupDigits(p.Code), core.FormatRupiah(float64(p.Amount))
	v.Amount, v.Due = v.AmountText, core.PayDeadline(expires)
	if p.Fee > 0 {
		v.FeeText = core.FormatRupiah(float64(p.Fee))
	}
	v.Late = core.Now().After(expires)
	s.renderPay(c, 200, v)
}

func (s *Server) payPage(c *gin.Context) {
	b, nonce := s.payBill(c)
	switch {
	case b == nil:
	case b.Pay != nil:
		s.renderPayInfo(c, b, nonce, "")
	case b.Reference != "" && strings.HasPrefix(b.PaymentURL, "https://"):
		c.Redirect(303, b.PaymentURL) // e-wallet, atau transaksi yang dibuat sebelum halaman ini menampilkan cara bayar
	default:
		s.renderPayChoices(c, b, nonce, "")
	}
}

func (s *Server) payPagePost(c *gin.Context) {
	b, nonce := s.payBill(c)
	if b == nil {
		return
	}
	if c.PostForm("check") != "" {
		s.payCheck(c, b, nonce)
		return
	}
	method := c.PostForm("method")
	if ok, _ := s.limit.Hit("bayar:buat:"+b.ID, 5, time.Minute); !ok {
		s.renderPayChoices(c, b, nonce, "Terlalu banyak percobaan. Coba lagi sebentar lagi.")
		return
	}
	url, err := s.store.StartTripayPayment(b.ID, method)
	if err != nil {
		var be core.BusinessError
		msg := "Pembayaran gagal dibuat. Coba lagi."
		if errors.As(err, &be) {
			msg = be.Error()
		}
		s.renderPayChoices(c, b, nonce, msg)
		return
	}
	if strings.HasSuffix(url, "/bayar/"+b.ID) {
		url = "/bayar/" + b.ID // halaman ini sendiri: tetap di alamat yang sedang dibuka
	}
	c.Redirect(303, url)
}

// payCheck: tombol "Sudah bayar? Cek status".
func (s *Server) payCheck(c *gin.Context, b *core.PayBill, nonce string) {
	if b.Pay == nil || b.Reference == "" {
		c.Redirect(303, "/bayar/"+b.ID)
		return
	}
	if ok, _ := s.limit.Hit("bayar:cek:"+b.ID, 6, time.Minute); !ok {
		s.renderPayInfo(c, b, nonce, "Terlalu sering dicek. Coba lagi sebentar lagi.")
		return
	}
	result := s.settleTripay(b.ID, b.Reference)
	if now := s.store.Bill(b.ID); now != nil && now.Status != "PENDING" {
		s.renderPayDone(c, now, nonce)
		return
	}
	notice := "Pembayaran belum masuk. Kalau baru saja membayar, tunggu sebentar lalu cek lagi."
	if result == "ERROR" {
		notice = "Status belum bisa dicek. Coba lagi sebentar lagi."
	}
	s.renderPayInfo(c, b, nonce, notice)
}

var payTmpl = template.Must(template.New("bayar").Parse(`{{define "chip"}}{{if .Logo}}<span class="chip logo" aria-hidden="true"><img src="{{.Logo}}" alt="{{.Label}}"></span>{{else}}<span class="chip" style="background:{{.Color}}" aria-hidden="true">{{.Label}}</span>{{end}}{{end}}<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex"><title>Pembayaran · {{.Brand}}</title>
<style>
:root{color-scheme:light;--navy:#0b223d;--ink:#0b1a2e;--muted:#5b6577;--line:#d8dee8;--paper:#f2f5fa;--tag:#f6c928}
*{box-sizing:border-box;margin:0;padding:0}
body{font-family:system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;background:var(--paper);color:var(--ink);line-height:1.45;font-variant-numeric:tabular-nums}
.top{background:var(--navy);color:#fff;padding:18px 18px 62px}
.top-in{display:flex;align-items:center;justify-content:space-between;gap:12px;max-width:460px;margin:0 auto}
.brand{display:flex;align-items:center;gap:10px;font-weight:800;font-size:18px}
.brand img{width:34px;height:34px;padding:5px;border-radius:9px;background:#fff;object-fit:contain}
.safe{display:flex;align-items:center;gap:6px;font-size:12px;opacity:.85;white-space:nowrap}
main{max-width:460px;margin:0 auto;padding:0 14px 28px}
.sum{position:relative;background:#fff;border:1px solid #dfe5ef;border-radius:18px;margin-top:-46px;padding:18px;box-shadow:0 8px 24px rgba(11,34,61,.12)}
.item{font-size:13px;color:var(--muted)}
.total{font-size:36px;font-weight:800;letter-spacing:-.02em;margin:2px 0 8px}
.due{display:inline-block;background:#fdf1c9;color:var(--ink);border-radius:99px;padding:5px 11px;font-size:12px;font-weight:600}
.fee{display:block;font-size:12px;color:var(--muted);margin-bottom:8px}
.side{display:none}
h2{font-size:13px;font-weight:700;margin:20px 2px 9px}
button{font:inherit;color:inherit;cursor:pointer}
.qris{display:flex;align-items:center;gap:11px;width:100%;text-align:left;background:#fff;border:2px solid var(--navy);border-radius:14px;padding:13px}
.qris b{display:block;font-size:15px}
.qris small{display:block;font-size:12px;color:var(--muted)}
.pick{margin-left:auto;background:var(--tag);border-radius:99px;font-size:11px;font-weight:700;padding:3px 8px}
.grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}
.tile{display:flex;align-items:center;gap:9px;width:100%;text-align:left;background:#fff;border:1px solid var(--line);border-radius:12px;padding:10px;font-weight:600;font-size:14px}
.tile:hover,.tile:focus-visible{border-color:var(--navy)}
.chip.logo{background:#fff;border:1px solid var(--line);padding:3px}
.chip img{display:block;max-width:100%;max-height:100%;object-fit:contain}
.chip{flex:none;display:inline-flex;align-items:center;justify-content:center;width:46px;height:30px;border-radius:7px;color:#fff;font-weight:800;font-size:11px}
.steps{display:flex;justify-content:center;gap:14px;font-size:12px;font-weight:600;color:#6d778a;margin:16px 0 14px}
.steps .on{color:var(--navy);font-weight:800}
.box{background:#fff;border:1px solid var(--line);border-radius:14px;padding:15px;margin-bottom:10px}
.head{display:flex;align-items:center;gap:10px;font-weight:700}
.lbl{font-size:12px;color:var(--muted);margin-top:14px}
.line{display:flex;align-items:center;justify-content:space-between;gap:10px}
.code{font-size:23px;font-weight:800;letter-spacing:.03em;overflow-wrap:anywhere}
.money{font-size:18px;font-weight:800}
.copy{flex:none;background:#fff;border:1.5px solid var(--navy);border-radius:9px;padding:6px 12px;font-size:13px;font-weight:700}
.qr{text-align:center}
.qr .head{justify-content:center}
.qr img{display:block;width:240px;height:240px;margin:14px auto 8px}
.qr a{font-size:13px;font-weight:700;color:var(--navy)}
details summary{cursor:pointer;font-weight:700;font-size:13px}
details ol{font-size:13px;padding:8px 0 0 18px}
details li{margin-bottom:4px}
.btn{display:block;width:100%;text-align:center;background:var(--navy);color:#fff;border:0;border-radius:12px;padding:14px;font-weight:700;font-size:15px}
.msg,.err,.note{border-radius:12px;padding:12px 14px;margin-top:16px;font-size:14px}
.msg{background:#fff;border:1px solid var(--line)}
.msg.ok{background:#e3f4e8;border-color:#a9d9b8;color:#14602c;font-weight:700}
.err{background:#fbe7e5;color:#8c1d18}
.note{background:#fdf1c9;margin:0 0 10px}
.foot{text-align:center;font-size:12px;color:var(--muted);margin-top:14px}
.back{display:block;text-align:center;margin-top:10px;font-weight:700;font-size:13px;color:var(--navy);text-decoration:none}
[hidden]{display:none!important}
.sum .back{display:none}
@media (min-width:900px){
.top{background:#fff;color:var(--ink);border-bottom:1px solid #dfe5ef;padding:12px 32px}
.top-in{max-width:none}
.safe{color:var(--muted)}
main{display:flex;align-items:stretch;max-width:1040px;margin:40px auto;padding:0;background:#fff;border:1px solid #dfe5ef;border-radius:22px;overflow:hidden;box-shadow:0 18px 48px rgba(11,34,61,.14)}
.sum{flex:none;width:360px;margin:0;padding:34px;border:0;border-radius:0;box-shadow:none;background:var(--navy);color:#fff}
.sum .item,.sum .fee{color:#c5cfdf}
.total{font-size:42px;margin:4px 0 12px}
.side{display:block;margin-top:40px;font-size:12px;color:#c5cfdf}
.sum .back{display:block;text-align:left;margin-top:18px;color:#fff}
.body{flex:1;min-width:0;padding:16px 30px 30px}
.grid{grid-template-columns:repeat(3,minmax(0,1fr))}
.body>.back,.body>.foot.picker{display:none}
}
</style></head><body>
<header class="top"><div class="top-in">
<span class="brand"><img src="{{.Logo}}" alt="">{{.Brand}}</span>
<span class="safe"><svg width="12" height="14" viewBox="0 0 12 14" aria-hidden="true"><rect x="1" y="6" width="10" height="7" rx="1.5" fill="#8fa0bd"/><path d="M3 6V4a3 3 0 0 1 6 0v2" fill="none" stroke="#8fa0bd" stroke-width="1.6"/></svg>Pembayaran aman</span>
</div></header>
<main>
<section class="sum">
{{if .Product}}<p class="item">{{.Product}}</p><p class="total">{{.Amount}}</p>
{{if .FeeText}}<span class="fee">Sudah termasuk biaya pembayaran {{.FeeText}}</span>{{end}}
{{if .Due}}<span class="due">Bayar sebelum {{.Due}}</span>{{end}}{{else}}<p class="item">Pembayaran</p>{{end}}
<p class="side">Diproses oleh Tripay.</p>
{{if .Back}}<a class="back" href="{{.Back}}">&larr; Kembali ke {{.Brand}}</a>{{end}}
</section>
<div class="body">
{{if .Error}}<p class="err" role="alert">{{.Error}}</p>{{end}}
{{if .Message}}<p class="msg{{if .Paid}} ok{{end}}" role="status">{{.Message}}</p>{{end}}
{{if or .QRIS .Groups}}<form method="post">
{{with .QRIS}}<h2>Paling cepat</h2>
<button type="submit" class="qris" name="method" value="{{.Code}}">{{template "chip" .Chip}}<span><b>{{.Title}}</b><small>Scan dari m-banking atau e-wallet apa saja</small></span><span class="pick">Disarankan</span></button>{{end}}
{{range .Groups}}<h2>{{.Name}}</h2><div class="grid">{{range .Options}}
<button type="submit" class="tile" name="method" value="{{.Code}}" title="{{.Name}}">{{template "chip" .Chip}}<span>{{.Title}}</span></button>{{end}}
</div>{{end}}
</form>
<p class="foot">Metode tidak bisa diganti setelah dipilih. Untuk ganti metode, buat tagihan baru.</p>
<p class="foot picker">Diproses oleh Tripay.</p>{{end}}
{{with .Pay}}<p class="steps"><span>&#10003; Pilih metode</span><span class="on">2 Bayar</span><span>3 {{$.Done}}</span></p>
{{if $.Notice}}<p class="note" role="status">{{$.Notice}}</p>{{end}}
{{if $.Late}}<p class="note" role="alert">Batas bayar sudah lewat. Kalau sudah membayar, tekan Cek status; kalau belum, buat tagihan baru.</p>
{{else}}
{{if .QRURL}}<div class="box qr"><p class="head">{{template "chip" $.Chip}}Scan untuk bayar</p>
<img src="{{.QRURL}}" alt="Kode QR pembayaran">
<p class="lbl">{{$.Brand}} · {{$.AmountText}}</p>
<p class="lbl">Bayar dari HP ini? <a href="{{.QRURL}}" target="_blank" rel="noopener noreferrer">Buka gambar QR</a>, simpan, lalu unggah dari galeri.</p></div>{{end}}
{{if .Code}}<div class="box"><p class="head">{{template "chip" $.Chip}}{{.Name}}</p>
<p class="lbl">Nomor pembayaran</p><div class="line"><span class="code">{{$.CodeText}}</span><button type="button" class="copy" data-copy="{{.Code}}" hidden>Salin</button></div>
<p class="lbl">Jumlah bayar (harus sama persis)</p><div class="line"><span class="money">{{$.AmountText}}</span><button type="button" class="copy" data-copy="{{.Amount}}" hidden>Salin</button></div></div>{{end}}
{{range $i, $s := .Steps}}<details class="box"{{if eq $i 0}} open{{end}}><summary>{{if $s.Title}}{{$s.Title}}{{else}}Cara bayar{{end}}</summary><ol>{{range $s.Lines}}<li>{{.}}</li>{{end}}</ol></details>{{end}}
{{end}}
<form method="post"><button type="submit" class="btn" name="check" value="1">Sudah bayar? Cek status</button></form>
<p class="foot">{{$.Auto}} otomatis setelah pembayaran masuk, walau halaman ini ditutup.</p>{{end}}
{{if .Back}}<a class="back" href="{{.Back}}">&larr; Kembali ke {{.Brand}}</a>{{end}}
</div>
</main>
{{if .Pay}}<script nonce="{{.Nonce}}">
if(navigator.clipboard)document.querySelectorAll("[data-copy]").forEach(function(b){b.hidden=false;b.addEventListener("click",function(){navigator.clipboard.writeText(b.dataset.copy).then(function(){b.textContent="Tersalin";setTimeout(function(){b.textContent="Salin"},1500)})})})
</script>{{end}}
</body></html>`))
