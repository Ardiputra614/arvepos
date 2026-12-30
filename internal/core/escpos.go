package core

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Padanan lib/escpos.ts: perintah ESC/POS untuk printer struk termal 58/80 mm (byte keluaran sama persis).

type ReceiptLine struct {
	Name     string   `json:"name"`
	Options  []string `json:"options,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	BaseUnit string   `json:"-"` // satuan dasar produk (untuk nota besar)
	Qty      float64  `json:"qty"`
	Price    int64    `json:"price"`
	Subtotal int64    `json:"subtotal"`
}

type ExtraLine struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type RasterLogo struct {
	W, H   int
	Raster []byte
}

// MarshalJSON meniru JSON.stringify Uint8Array di versi Next.js ({"0":..,"1":..}).
func (l RasterLogo) MarshalJSON() ([]byte, error) {
	m := make(map[string]byte, len(l.Raster))
	for i, b := range l.Raster {
		m[strconv.Itoa(i)] = b
	}
	return json.Marshal(struct {
		W      int             `json:"w"`
		H      int             `json:"h"`
		Raster map[string]byte `json:"raster"`
	}{l.W, l.H, m})
}

type ReceiptData struct {
	ShopName        string        `json:"shopName"`
	Address         *string       `json:"address"`
	Phone           *string       `json:"phone"`
	Number          string        `json:"number"`
	DateText        string        `json:"dateText"`
	Cashier         string        `json:"cashier"`
	Items           []ReceiptLine `json:"items"`
	Subtotal        int64         `json:"subtotal"`
	Discount        int64         `json:"discount"`
	Tax             int64         `json:"tax"`
	Service         int64         `json:"service"`
	ServiceLabel    string        `json:"serviceLabel"`
	Total           int64         `json:"total"`
	PaymentMethod   string        `json:"paymentMethod"`
	Paid            int64         `json:"paid"`
	Change          int64         `json:"change"`
	Footer          *string       `json:"footer"`
	QueueLabel      *string       `json:"queueLabel"`
	QueueEtaMinutes *int          `json:"queueEtaMinutes"`
	QueueReadyText  *string       `json:"queueReadyText"`
	DineLabel       *string       `json:"dineLabel"`
	Branding        *string       `json:"branding"`
	ExtraLines      []ExtraLine   `json:"extraLines"`
	Voided          bool          `json:"voided"`
	Logo            *RasterLogo   `json:"logo"`
	// Untuk nota besar dan surat jalan (nota.go); tidak dicetak sebagai kolom sendiri di struk kecil.
	Customer        *NotaCustomer `json:"customer,omitempty"`
	Credit          int64         `json:"creditAmount,omitempty"`
	Due             int64         `json:"dueAmount,omitempty"`
	DueDate         string        `json:"dueDate,omitempty"`
	DeliveryAddress string        `json:"deliveryAddress,omitempty"`
	DeliveryFee     int64         `json:"deliveryFee,omitempty"`
	Delivery        *DeliveryNote `json:"-"` // surat jalan satu kiriman (deliveries.go)
	// Promo: baris potongan promo (beli X gratis Y, minimal belanja) di bawah subtotal; Saved = total hemat pembeli
	// termasuk harga promo dan tebus murah. Discount hanya diskon kasir + poin. Rounding = pembulatan tunai.
	Promos   []ReceiptPromo `json:"promos,omitempty"`
	Rounding int64          `json:"rounding,omitempty"`
	Saved    int64          `json:"saved,omitempty"`
}

type DeliveryNote struct{ Driver, Recipient, Phone, Date, Trip, Note string }

type ReceiptPromo struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}

type NotaCustomer struct {
	Name    string `json:"name"`
	Phone   string `json:"phone,omitempty"`
	Address string `json:"address,omitempty"`
}

const (
	esc = 0x1b
	gs  = 0x1d
	lf  = 0x0a
)

func ColumnsFor(width int) int {
	if width == 58 {
		return 32
	}
	return 48
}

// FormatMoney: 12000 → "12.000" (tanpa "Rp").
func FormatMoney(n float64) string {
	sign := ""
	if n < 0 {
		sign = "-"
	}
	return sign + thousands(int64(JSRound(math.Abs(n))))
}

var nonASCII = regexp.MustCompile(`[^\x20-\x7e]`)

// ascii: printer struk hanya mengenal ASCII; karakter lain jadi "?" (per karakter UTF-16 seperti JavaScript).
func ascii(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 0x20 && r <= 0x7e:
			b.WriteRune(r)
		case r > 0xffff:
			b.WriteString("??") // pasangan surrogate di JavaScript
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

func Row(left, right string, cols int) string {
	r := ascii(right)
	room := cols - len(r) - 1
	l := ascii(left)
	if room < 0 {
		room = 0
	}
	if len(l) > room {
		l = l[:room]
	}
	pad := cols - len(l) - len(r)
	if pad < 1 {
		pad = 1
	}
	return l + strings.Repeat(" ", pad) + r
}

func Wrap(text string, cols int) []string {
	out := []string{}
	line := ""
	for _, word := range strings.Fields(ascii(text)) {
		if len(word) > cols {
			if line != "" {
				out = append(out, line)
			}
			line = ""
			for i := 0; i < len(word); i += cols {
				end := i + cols
				if end > len(word) {
					end = len(word)
				}
				out = append(out, word[i:end])
			}
			continue
		}
		switch {
		case line == "":
			line = word
		case len(line)+1+len(word) <= cols:
			line += " " + word
		default:
			out = append(out, line)
			line = word
		}
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

func RasterImage(w, h int, raster []byte) []byte {
	xb := w / 8
	return append([]byte{gs, 0x76, 0x30, 0, byte(xb & 0xff), byte(xb >> 8 & 0xff), byte(h & 0xff), byte(h >> 8 & 0xff)}, raster...)
}

// BuildReceipt: data struk → byte siap kirim ke printer.
func BuildReceipt(d ReceiptData, width int) []byte {
	cols := ColumnsFor(width)
	dash := strings.Repeat("-", cols)
	var b []byte
	line := func(s string) { b = append(b, s...); b = append(b, lf) }
	align := func(n byte) { b = append(b, esc, 0x61, n) }
	bold := func(on bool) {
		v := byte(0)
		if on {
			v = 1
		}
		b = append(b, esc, 0x45, v)
	}
	b = append(b, esc, 0x40)
	align(1)
	if d.Logo != nil && len(d.Logo.Raster) == d.Logo.W/8*d.Logo.H {
		b = append(b, RasterImage(d.Logo.W, d.Logo.H, d.Logo.Raster)...)
		b = append(b, lf)
	}
	bold(true)
	for _, l := range Wrap(d.ShopName, cols) {
		line(l)
	}
	bold(false)
	head := []string{}
	if d.Address != nil {
		head = Wrap(*d.Address, cols)
	}
	if d.Phone != nil && *d.Phone != "" {
		head = append(head, ascii(*d.Phone))
	}
	for _, l := range head {
		line(l)
	}
	align(0)
	line(dash)
	line(Row("No", d.Number, cols))
	line(Row("Tanggal", d.DateText, cols))
	line(Row("Kasir", d.Cashier, cols))
	for _, x := range d.ExtraLines {
		line(Row(x.Label, x.Value, cols))
	}
	if d.DineLabel != nil && *d.DineLabel != "" {
		align(1)
		bold(true)
		line("** " + strings.ToUpper(ascii(*d.DineLabel)) + " **")
		bold(false)
		align(0)
	}
	if d.Voided {
		align(1)
		bold(true)
		line("** DIBATALKAN **")
		bold(false)
		align(0)
	}
	line(dash)
	for _, it := range d.Items {
		for _, l := range Wrap(it.Name, cols) {
			line(l)
		}
		for _, o := range it.Options {
			for _, l := range Wrap("  + "+o, cols) {
				line(l)
			}
		}
		line(Row("  "+receiptQuantity(it)+" x "+FormatMoney(float64(it.Price)), FormatMoney(float64(it.Subtotal)), cols))
	}
	line(dash)
	line(Row("Subtotal", FormatMoney(float64(d.Subtotal)), cols))
	for _, p := range d.Promos {
		line(Row(ascii("Promo "+p.Name), "-"+FormatMoney(float64(p.Amount)), cols))
	}
	if d.Discount > 0 {
		line(Row("Diskon", "-"+FormatMoney(float64(d.Discount)), cols))
	}
	if d.Service > 0 {
		line(Row(d.serviceName(), FormatMoney(float64(d.Service)), cols))
	}
	if d.Tax > 0 {
		line(Row("Pajak", FormatMoney(float64(d.Tax)), cols))
	}
	if d.DeliveryFee > 0 {
		line(Row("Ongkir", FormatMoney(float64(d.DeliveryFee)), cols))
	}
	if d.Rounding > 0 {
		line(Row("Pembulatan", "-"+FormatMoney(float64(d.Rounding)), cols))
	}
	bold(true)
	line(Row("TOTAL", FormatMoney(float64(d.Total)), cols))
	bold(false)
	line(Row(d.PaymentMethod, FormatMoney(float64(d.Paid)), cols))
	if d.Change > 0 {
		line(Row("Kembali", FormatMoney(float64(d.Change)), cols))
	}
	if d.Saved > 0 {
		line(Row("Anda hemat", FormatMoney(float64(d.Saved)), cols))
	}
	line(dash)
	align(1)
	if d.QueueLabel != nil && *d.QueueLabel != "" {
		line("No. Antrean")
		bold(true)
		b = append(b, gs, 0x21, 0x11)
		line(ascii(*d.QueueLabel))
		b = append(b, gs, 0x21, 0x00)
		bold(false)
		if d.QueueEtaMinutes != nil && *d.QueueEtaMinutes != 0 {
			line("Estimasi " + itoa(*d.QueueEtaMinutes) + " menit")
			if d.QueueReadyText != nil && *d.QueueReadyText != "" {
				bold(true)
				line("Siap sekitar " + ascii(*d.QueueReadyText))
				bold(false)
			}
		}
		line(dash)
	}
	for _, l := range Wrap(d.footerText(), cols) {
		line(l)
	}
	if d.Branding != nil && *d.Branding != "" {
		for _, l := range Wrap(*d.Branding, cols) {
			line(l)
		}
	}
	b = append(b, lf, lf, lf, gs, 0x56, 0x42, 0x00)
	return b
}

// ReceiptText: struk sebagai teks biasa (mis. dikirim lewat WhatsApp).
func ReceiptText(d ReceiptData, width int) string {
	cols := ColumnsFor(width)
	dash := strings.Repeat("-", cols)
	center := func(s string) string {
		if pad := (cols - len(s)) / 2; pad > 0 {
			return strings.Repeat(" ", pad) + s
		}
		return s
	}
	var out []string
	add := func(lines ...string) { out = append(out, lines...) }
	for _, l := range Wrap(d.ShopName, cols) {
		add(center(l))
	}
	if d.Address != nil {
		for _, l := range Wrap(*d.Address, cols) {
			add(center(l))
		}
	}
	if d.Phone != nil && *d.Phone != "" {
		add(center(ascii(*d.Phone)))
	}
	add(dash, Row("No", d.Number, cols), Row("Tanggal", d.DateText, cols), Row("Kasir", d.Cashier, cols))
	for _, x := range d.ExtraLines {
		add(Row(x.Label, x.Value, cols))
	}
	if d.DineLabel != nil && *d.DineLabel != "" {
		add(center("** " + strings.ToUpper(ascii(*d.DineLabel)) + " **"))
	}
	if d.Voided {
		add(center("** DIBATALKAN **"))
	}
	add(dash)
	for _, it := range d.Items {
		add(Wrap(it.Name, cols)...)
		for _, o := range it.Options {
			add(Wrap("  + "+o, cols)...)
		}
		add(Row("  "+receiptQuantity(it)+" x "+FormatMoney(float64(it.Price)), FormatMoney(float64(it.Subtotal)), cols))
	}
	add(dash, Row("Subtotal", FormatMoney(float64(d.Subtotal)), cols))
	for _, p := range d.Promos {
		add(Row(ascii("Promo "+p.Name), "-"+FormatMoney(float64(p.Amount)), cols))
	}
	if d.Discount > 0 {
		add(Row("Diskon", "-"+FormatMoney(float64(d.Discount)), cols))
	}
	if d.Service > 0 {
		add(Row(d.serviceName(), FormatMoney(float64(d.Service)), cols))
	}
	if d.Tax > 0 {
		add(Row("Pajak", FormatMoney(float64(d.Tax)), cols))
	}
	if d.DeliveryFee > 0 {
		add(Row("Ongkir", FormatMoney(float64(d.DeliveryFee)), cols))
	}
	if d.Rounding > 0 {
		add(Row("Pembulatan", "-"+FormatMoney(float64(d.Rounding)), cols))
	}
	add(Row("TOTAL", FormatMoney(float64(d.Total)), cols), Row(d.PaymentMethod, FormatMoney(float64(d.Paid)), cols))
	if d.Change > 0 {
		add(Row("Kembali", FormatMoney(float64(d.Change)), cols))
	}
	if d.Saved > 0 {
		add(Row("Anda hemat", FormatMoney(float64(d.Saved)), cols))
	}
	add(dash)
	if d.QueueLabel != nil && *d.QueueLabel != "" {
		add(center("No. Antrean"), center("*** "+ascii(*d.QueueLabel)+" ***"))
		if d.QueueEtaMinutes != nil && *d.QueueEtaMinutes != 0 {
			add(center("Estimasi " + itoa(*d.QueueEtaMinutes) + " menit"))
			if d.QueueReadyText != nil && *d.QueueReadyText != "" {
				add(center("Siap sekitar " + ascii(*d.QueueReadyText)))
			}
		}
		add(dash)
	}
	for _, l := range Wrap(d.footerText(), cols) {
		add(center(l))
	}
	if d.Branding != nil && *d.Branding != "" {
		for _, l := range Wrap(*d.Branding, cols) {
			add(center(l))
		}
	}
	return strings.Join(out, "\n")
}

type QueueTicketPrint struct {
	ShopName, Label, DateText string
	Lines                     []string
	Footer                    *string
}

// BuildQueueTicket: tiket antrean dengan nomor besar (4×) di tengah.
func BuildQueueTicket(d QueueTicketPrint, width int) []byte {
	cols := ColumnsFor(width)
	var b []byte
	line := func(s string) { b = append(b, ascii(s)...); b = append(b, lf) }
	b = append(b, esc, 0x40, esc, 0x61, 1, esc, 0x45, 1)
	for _, l := range Wrap(d.ShopName, cols) {
		line(l)
	}
	b = append(b, esc, 0x45, 0)
	line("Nomor antrean")
	b = append(b, gs, 0x21, 0x33)
	line(d.Label)
	b = append(b, gs, 0x21, 0x00)
	for _, l := range d.Lines {
		for _, w := range Wrap(l, cols) {
			line(w)
		}
	}
	line(d.DateText)
	line(strings.Repeat("-", cols))
	footer := "Mohon tunggu sampai nomor dipanggil."
	if d.Footer != nil {
		footer = *d.Footer
	}
	for _, l := range Wrap(footer, cols) {
		line(l)
	}
	b = append(b, lf, lf, lf, gs, 0x56, 0x42, 0x00)
	return b
}

// DensityCommands: kepekatan cetak 0 = standar (tanpa perintah), 1 = tipis, 2 = lebih tipis.
// Sama dengan aplikasi HP (lib/core/escpos.dart): GS ( K fn 49 (Epson), ESC 7 (waktu panas printer mini), DC2 # (kepekatan).
func DensityCommands(level int) []byte {
	if level <= 0 {
		return nil
	}
	thin := level >= 2
	pick := func(a, b byte) byte {
		if thin {
			return b
		}
		return a
	}
	return []byte{gs, 0x28, 0x4b, 0x02, 0x00, 0x31, pick(0xfd, 0xfa), esc, 0x37, 7, pick(60, 40), 2, 0x12, 0x23, (2 << 5) | pick(6, 2)}
}

// WithDensity: sisipkan perintah kepekatan setelah ESC @ di awal data (atau di depan bila tanpa reset).
func WithDensity(b []byte, level int) []byte {
	cmd := DensityCommands(level)
	if len(cmd) == 0 {
		return b
	}
	if len(b) >= 2 && b[0] == esc && b[1] == 0x40 {
		out := append([]byte{esc, 0x40}, cmd...)
		return append(out, b[2:]...)
	}
	return append(cmd, b...)
}

func (d ReceiptData) serviceName() string {
	if d.ServiceLabel != "" {
		return ascii(d.ServiceLabel)
	}
	return DefaultServiceLabel
}

// DefaultReceiptFooter: ucapan di bawah struk bila toko belum mengisi "Teks bawah struk" (cocok untuk semua jenis usaha).
const DefaultReceiptFooter = "Terima kasih sudah berbelanja"

func (d ReceiptData) footerText() string {
	if d.Footer != nil && strings.TrimSpace(*d.Footer) != "" {
		return *d.Footer
	}
	return DefaultReceiptFooter
}

func receiptQuantity(it ReceiptLine) string {
	qty := JSNum(it.Qty)
	if it.Unit != "" {
		qty += " " + it.Unit
	}
	return qty
}
