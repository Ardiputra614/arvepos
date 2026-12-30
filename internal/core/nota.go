package core

import (
	"strings"
	"unicode/utf8"
)

// Nota besar dan surat jalan untuk kertas continuous form 9,5 x 5,5 inci (NCR rangkap) di printer dot matrix,
// mis. Epson LX-310: 80 kolom (10 cpi), 33 baris per halaman. Hasilnya teks polos; BuildNotaBytes menambah
// perintah ESC/P (reset, panjang halaman, form feed) untuk dikirim langsung ke printer.

const (
	notaCols      = 80
	notaPageLines = 33 // 5,5 inci x 6 baris per inci
	notaItemRows  = 12 // baris barang per halaman
)

var satuan = []string{"", "satu", "dua", "tiga", "empat", "lima", "enam", "tujuh", "delapan", "sembilan", "sepuluh", "sebelas"}

// Terbilang: 125500 → "seratus dua puluh lima ribu lima ratus".
func Terbilang(n int64) string {
	switch {
	case n < 0:
		return "minus " + Terbilang(-n)
	case n == 0:
		return "nol"
	}
	return strings.TrimSpace(terbilang(n))
}

func terbilang(n int64) string {
	switch {
	case n < 12:
		return satuan[n]
	case n < 20:
		return terbilang(n-10) + " belas"
	case n < 100:
		return strings.TrimSpace(terbilang(n/10) + " puluh " + terbilang(n%10))
	case n < 200:
		return strings.TrimSpace("seratus " + terbilang(n-100))
	case n < 1000:
		return strings.TrimSpace(terbilang(n/100) + " ratus " + terbilang(n%100))
	case n < 2000:
		return strings.TrimSpace("seribu " + terbilang(n-1000))
	case n < 1_000_000:
		return strings.TrimSpace(terbilang(n/1000) + " ribu " + terbilang(n%1000))
	case n < 1_000_000_000:
		return strings.TrimSpace(terbilang(n/1_000_000) + " juta " + terbilang(n%1_000_000))
	case n < 1_000_000_000_000:
		return strings.TrimSpace(terbilang(n/1_000_000_000) + " miliar " + terbilang(n%1_000_000_000))
	}
	return strings.TrimSpace(terbilang(n/1_000_000_000_000) + " triliun " + terbilang(n%1_000_000_000_000))
}

func notaASCII(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r < 127 {
			b.WriteRune(r)
		} else if r == '\n' || r == '\t' {
			b.WriteByte(' ')
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}

func notaCut(s string, n int) string {
	s = notaASCII(s)
	if utf8.RuneCountInString(s) > n {
		return s[:n]
	}
	return s
}
func padR(s string, n int) string { s = notaCut(s, n); return s + strings.Repeat(" ", n-len(s)) }
func padL(s string, n int) string { s = notaCut(s, n); return strings.Repeat(" ", n-len(s)) + s }
func two(left, right string) string {
	left, right = notaASCII(left), notaASCII(right)
	if len(left)+len(right)+1 > notaCols {
		left = notaCut(left, notaCols-len(right)-1)
	}
	return left + strings.Repeat(" ", notaCols-len(left)-len(right)) + right
}

func wrapText(s string, width int) []string {
	out, line := []string{}, ""
	for _, w := range strings.Fields(notaASCII(s)) {
		if line != "" && len(line)+1+len(w) > width {
			out, line = append(out, line), ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

// BuildNota: halaman-halaman teks (tiap halaman notaPageLines baris). kind "nota" (dengan harga) atau
// "surat-jalan" (tanpa harga, dengan kolom penerima).
func BuildNota(r *ReceiptData, kind string) [][]string {
	delivery := kind == "surat-jalan"
	title := "NOTA PENJUALAN"
	if delivery {
		title = "SURAT JALAN"
	}
	if r.Voided {
		title += " (DIBATALKAN)"
	}
	cust, addr, phone := "Umum", "", ""
	if r.Customer != nil {
		cust, addr, phone = r.Customer.Name, r.Customer.Address, r.Customer.Phone
	}
	if r.DeliveryAddress != "" {
		addr = r.DeliveryAddress
	}
	// Surat jalan satu kiriman: penerima, tanggal antar, sopir, dan "Kiriman 1 dari 2".
	driver, trip := "", ""
	date := "Tanggal: " + r.DateText
	var foot []string
	if v := r.Delivery; delivery && v != nil {
		if v.Recipient != "" && v.Recipient != cust {
			if r.Customer == nil {
				cust = v.Recipient
			} else {
				cust = notaCut(cust, 22) + " / " + v.Recipient
			}
		}
		if v.Phone != "" {
			phone = v.Phone
		}
		if v.Date != "" {
			date = "Tanggal antar: " + v.Date
		}
		driver, trip = v.Driver, v.Trip
		if v.Note != "" {
			foot = wrapText("Catatan: "+v.Note, 44)
		}
	}
	type row struct{ no, name, qty, price, sub string }
	rows := []row{}
	for i, it := range r.Items {
		name := it.Name
		if len(it.Options) > 0 {
			name += " (" + strings.Join(it.Options, ", ") + ")"
		}
		rows = append(rows, row{itoa(i + 1), name, notaQty(it), FormatMoney(float64(it.Price)), FormatMoney(float64(it.Subtotal))})
	}
	pages := (len(rows) + notaItemRows - 1) / notaItemRows
	if pages == 0 {
		pages = 1
	}
	line := strings.Repeat("-", notaCols)
	out := [][]string{}
	for p := 0; p < pages; p++ {
		var l []string
		add := func(s string) { l = append(l, s) }
		shopAddr, shopPhone := deref(r.Address), deref(r.Phone)
		add(two(strings.ToUpper(notaCut(r.ShopName, 44)), title))
		add(two(notaCut(shopAddr, 50), "No: "+r.Number))
		tel := ""
		if shopPhone != "" {
			tel = "Telp " + shopPhone
		}
		add(two(tel, date))
		add(line)
		add(two("Kepada: "+notaCut(cust, 40), "Kasir: "+notaCut(r.Cashier, 20)))
		a := wrapText(addr, 60)
		a1, a2 := "", ""
		if len(a) > 0 {
			a1 = a[0]
		}
		if len(a) > 1 {
			a2 = a[1]
		}
		hal := ""
		if pages > 1 {
			hal = "Hal " + itoa(p+1) + "/" + itoa(pages)
		}
		if trip != "" {
			hal = strings.TrimSpace(trip + "  " + hal)
		}
		add(two("Alamat: "+a1, hal))
		tp := ""
		if phone != "" {
			tp = "Telp: " + phone
		}
		add(two("        "+a2, tp))
		add(line)
		if delivery {
			add(padR("No", 4) + padR("Nama barang", 58) + padL("Jumlah", 18))
		} else {
			add(padR("No", 4) + padR("Nama barang", 36) + padL("Jumlah", 12) + padL("Harga", 13) + padL("Subtotal", 15))
		}
		add(line)
		for i := 0; i < notaItemRows; i++ {
			k := p*notaItemRows + i
			if k >= len(rows) {
				add("")
				continue
			}
			x := rows[k]
			if delivery {
				add(padR(x.no, 4) + padR(x.name, 58) + padL(x.qty, 18))
			} else {
				add(padR(x.no, 4) + padR(x.name, 36) + padL(x.qty, 12) + padL(x.price, 13) + padL(x.sub, 15))
			}
		}
		add(line)
		last := p == pages-1
		// Kiri: terbilang / catatan. Kanan: jumlah.
		left := []string{}
		right := [][2]string{}
		if last && !delivery {
			left = append(left, wrapText("Terbilang: "+Terbilang(r.Total)+" rupiah", 44)...)
			if r.Subtotal != r.Total {
				right = append(right, [2]string{"Subtotal", FormatMoney(float64(r.Subtotal))})
			}
			for _, p := range r.Promos {
				right = append(right, [2]string{"Promo " + p.Name, "-" + FormatMoney(float64(p.Amount))})
			}
			if r.Rounding > 0 {
				right = append(right, [2]string{"Pembulatan", "-" + FormatMoney(float64(r.Rounding))})
			}
			if r.Discount > 0 {
				right = append(right, [2]string{"Diskon", "-" + FormatMoney(float64(r.Discount))})
			}
			if r.Service > 0 {
				right = append(right, [2]string{notaCut(r.serviceName(), 14), FormatMoney(float64(r.Service))})
			}
			if r.Tax > 0 {
				right = append(right, [2]string{"Pajak", FormatMoney(float64(r.Tax))})
			}
			if r.DeliveryFee > 0 {
				right = append(right, [2]string{"Ongkir", FormatMoney(float64(r.DeliveryFee))})
			}
			right = append(right, [2]string{"TOTAL", FormatMoney(float64(r.Total))})
			if r.Credit > 0 {
				if r.Paid > 0 {
					right = append(right, [2]string{"Uang muka", FormatMoney(float64(r.Paid))})
				}
				if paidLater := r.Credit - r.Due; paidLater > 0 {
					right = append(right, [2]string{"Sudah dicicil", FormatMoney(float64(paidLater))})
				}
				right = append(right, [2]string{"Sisa piutang", FormatMoney(float64(r.Due))})
				if r.DueDate != "" {
					left = append(left, "Jatuh tempo: "+r.DueDate)
				}
			} else {
				right = append(right, [2]string{"Bayar (" + r.PaymentMethod + ")", FormatMoney(float64(r.Paid))})
				if r.Change > 0 {
					right = append(right, [2]string{"Kembali", FormatMoney(float64(r.Change))})
				}
			}
		} else if last && delivery {
			left = append(left, "Barang diterima dalam keadaan baik dan jumlah sesuai.")
			left = append(left, foot...)
		} else {
			left = append(left, "Bersambung ke halaman berikutnya...")
		}
		for len(right) > 6 { // paling banyak 6 baris jumlah: buang rincian paling atas
			right = right[1:]
		}
		// Surat jalan tidak punya baris jumlah, jadi bloknya lebih pendek supaya baris nama sopir muat di lembar 33 baris.
		totals := 6
		if delivery {
			totals = 4
		}
		for i := 0; i < totals; i++ {
			lt, rt := "", ""
			if i < len(left) {
				lt = left[i]
			}
			if i < len(right) {
				rt = padR(right[i][0], 16) + padL(right[i][1], 16)
			}
			add(two(lt, rt))
		}
		add("")
		if delivery {
			add(padR("   Penerima,", 27) + padR("   Pengirim / Sopir,", 27) + "   Hormat kami,")
		} else {
			add(padR("   Penerima,", 54) + "   Hormat kami,")
		}
		add("")
		add("")
		if delivery {
			name := "................."
			if n := notaCut(driver, 21); n != "" {
				name = n
			}
			add(padR("(.................)", 27) + padR("("+name+")", 27) + "(.................)")
		} else {
			add(padR("(.................)", 54) + "(.................)")
		}
		for len(l) < notaPageLines {
			l = append(l, "")
		}
		out = append(out, l[:notaPageLines])
	}
	return out
}

// NotaText: teks polos (untuk ditampilkan/dicetak browser dengan huruf monospace).
func NotaText(r *ReceiptData, kind string) string {
	var b strings.Builder
	for i, p := range BuildNota(r, kind) {
		if i > 0 {
			b.WriteString("\f")
		}
		b.WriteString(strings.Join(p, "\n"))
		b.WriteString("\n")
	}
	return b.String()
}

// BuildNotaBytes: perintah ESC/P untuk printer dot matrix: reset, 10 cpi, 6 baris/inci, panjang halaman 33 baris,
// lalu form feed di tiap akhir halaman supaya kertas continuous form berhenti tepat di sobekan.
func BuildNotaBytes(r *ReceiptData, kind string) []byte {
	out := []byte{0x1b, '@', 0x1b, 'P', 0x1b, '2', 0x1b, 'C', notaPageLines}
	for _, p := range BuildNota(r, kind) {
		for i, l := range p {
			if i == 0 {
				out = append(out, 0x1b, 'E') // tebal untuk baris nama toko / judul
				out = append(out, []byte(strings.TrimRight(l, " "))...)
				out = append(out, 0x1b, 'F', '\r', '\n')
				continue
			}
			if i == len(p)-1 {
				break // baris terakhir diganti form feed
			}
			out = append(out, []byte(strings.TrimRight(l, " "))...)
			out = append(out, '\r', '\n')
		}
		out = append(out, 0x0c)
	}
	return out
}

// notaQty: "5 sak", "2 Dus", atau "3" bila satuan tidak diketahui.
func notaQty(it ReceiptLine) string {
	u := it.Unit
	if u == "" {
		u = it.BaseUnit
	}
	if u == "" {
		return JSNum(it.Qty)
	}
	return JSNum(it.Qty) + " " + u
}
