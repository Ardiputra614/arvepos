package core

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Promo otomatis per toko/cabang. Aturan hitung di sini SAMA PERSIS dengan aplikasi HP (lib/core/promo.dart) dan web
// (web/src/lib/promo.ts); kasus uji bersama ada di testdata/promo_cases.json.
//
// Jenis:
//   - PRICE     harga promo produk: harga satuan menjadi PromoPrice (+ harga pilihan tambahan) bila lebih murah.
//   - BXGY      beli BuyQty produk X gratis GetQty produk Y (Y kosong = X). Batas = maksimal barang gratis per struk.
//   - TEBUS     tebus murah: belanja >= MinSpend boleh membeli produk ProductID seharga PromoPrice, maksimal Limit per struk
//     (0 = 1). Ditambahkan kasir sebagai baris khusus (promoId).
//   - MIN_SPEND diskon minimal belanja: belanja >= MinSpend dapat potongan nominal (AMOUNT) atau persen (PERCENT, dibatasi
//     MaxDiscount bila > 0). Hanya satu promo jenis ini per struk (yang potongannya terbesar).
//
// Urutan: PRICE → BXGY → hitung "belanja" (barang biasa + item manual, sesudah PRICE dan BXGY, tanpa baris tebus) →
// TEBUS → MIN_SPEND. Harga promo dan bonus hanya untuk barang yang dijual dalam satuan dasar (bukan dus/pak).
// Waktu berlaku memakai jam WIB: tanggal mulai/selesai (YYYY-MM-DD, termasuk), hari (1=Senin … 7=Minggu), jam HH:MM
// (dari termasuk, sampai tidak termasuk).

const (
	PromoPrice    = "PRICE"
	PromoBXGY     = "BXGY"
	PromoTebus    = "TEBUS"
	PromoMinSpend = "MIN_SPEND"
)

type Promo struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Active        bool   `json:"active"`
	StartDate     string `json:"startDate"`
	EndDate       string `json:"endDate"`
	Days          string `json:"days"`
	TimeFrom      string `json:"timeFrom"`
	TimeTo        string `json:"timeTo"`
	ProductID     string `json:"productId"`
	GetProductID  string `json:"getProductId"`
	PromoPrice    int64  `json:"promoPrice"`
	MinSpend      int64  `json:"minSpend"`
	DiscountType  string `json:"discountType"`
	DiscountValue int64  `json:"discountValue"`
	MaxDiscount   int64  `json:"maxDiscount"`
	BuyQty        int64  `json:"buyQty"`
	GetQty        int64  `json:"getQty"`
	Limit         int64  `json:"limitPerSale"`
}

var wib = time.FixedZone("WIB", 7*3600)

// ActiveAt: promo aktif dan berada dalam periode, hari, dan jamnya (WIB).
func (p Promo) ActiveAt(t time.Time) bool {
	if !p.Active {
		return false
	}
	w := t.In(wib)
	date := w.Format("2006-01-02")
	if p.StartDate != "" && date < p.StartDate {
		return false
	}
	if p.EndDate != "" && date > p.EndDate {
		return false
	}
	if p.Days != "" {
		wd := int(w.Weekday())
		if wd == 0 {
			wd = 7
		}
		ok := false
		for _, d := range strings.Split(p.Days, ",") {
			if strings.TrimSpace(d) == strconv.Itoa(wd) {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	hm := w.Format("15:04")
	if p.TimeFrom != "" && hm < p.TimeFrom {
		return false
	}
	if p.TimeTo != "" && hm >= p.TimeTo {
		return false
	}
	return true
}

// PromoLine: satu baris keranjang untuk mesin promo.
type PromoLine struct {
	ProductID string  `json:"productId"`
	ParentID  string  `json:"parentId"`
	Qty       float64 `json:"qty"`
	Price     int64   `json:"price"` // harga satuan sebelum promo (sudah termasuk pilihan tambahan)
	Extra     int64   `json:"extra"` // harga pilihan tambahan
	BaseUnit  bool    `json:"baseUnit"`
	PromoID   string  `json:"promoId"` // baris tebus murah
}

type AppliedPromo struct {
	PromoID string  `json:"promoId"`
	Name    string  `json:"name"`
	Kind    string  `json:"kind"`
	Amount  int64   `json:"amount"` // penghematan pembeli (rupiah)
	Qty     float64 `json:"qty"`
}

type TebusOffer struct {
	PromoID   string `json:"promoId"`
	Name      string `json:"name"`
	ProductID string `json:"productId"`
	Price     int64  `json:"price"`
	MinSpend  int64  `json:"minSpend"`
	Limit     int64  `json:"limit"`
	Used      int64  `json:"used"`
	Eligible  bool   `json:"eligible"`
}

type PromoResult struct {
	Prices        []int64        `json:"prices"`        // harga satuan per baris sesudah harga promo/tebus
	Applied       []AppliedPromo `json:"applied"`       // urut: PRICE, BXGY, TEBUS, MIN_SPEND
	PromoDiscount int64          `json:"promoDiscount"` // potongan di bawah subtotal (BXGY + MIN_SPEND)
	Spend         int64          `json:"spend"`         // belanja untuk syarat tebus murah dan minimal belanja
	Offers        []TebusOffer   `json:"offers"`
	Errors        []string       `json:"errors"` // baris tebus yang tidak memenuhi syarat
}

func promoMatches(pid string, l PromoLine) bool {
	return pid != "" && (l.ProductID == pid || l.ParentID == pid)
}

func jsRoundI(x float64) int64 { return int64(math.Floor(x + 0.5)) }

// ApplyPromos: hitung promo untuk keranjang. promos boleh berisi promo tidak aktif; waktu menentukan yang berlaku.
func ApplyPromos(promos []Promo, lines []PromoLine, customTotal float64, at time.Time) PromoResult {
	res := PromoResult{Prices: make([]int64, len(lines)), Applied: []AppliedPromo{}, Offers: []TebusOffer{}, Errors: []string{}}
	var act []Promo
	for _, p := range promos {
		if p.ActiveAt(at) {
			act = append(act, p)
		}
	}
	sort.SliceStable(act, func(i, j int) bool { return act[i].ID < act[j].ID })
	for i, l := range lines {
		res.Prices[i] = l.Price
	}
	// 1. Harga promo.
	saving := map[string]float64{}
	savingQty := map[string]float64{}
	for i, l := range lines {
		if l.PromoID != "" || !l.BaseUnit {
			continue
		}
		best, bestID := l.Price, ""
		for _, p := range act {
			if p.Kind != PromoPrice || !promoMatches(p.ProductID, l) {
				continue
			}
			c := max(0, p.PromoPrice+l.Extra)
			if c < best {
				best, bestID = c, p.ID
			}
		}
		if bestID != "" {
			res.Prices[i] = best
			saving[bestID] += float64(l.Price-best) * l.Qty
			savingQty[bestID] += l.Qty
		}
	}
	byID := map[string]Promo{}
	for _, p := range act {
		byID[p.ID] = p
	}
	for _, p := range act {
		if p.Kind == PromoPrice {
			if v, ok := saving[p.ID]; ok {
				res.Applied = append(res.Applied, AppliedPromo{p.ID, p.Name, p.Kind, jsRoundI(v), savingQty[p.ID]})
			}
		}
	}
	// 2. Beli X gratis Y: tiap promo dihitung sendiri, lalu dipilih yang potongannya terbesar tanpa produk yang sama.
	type cand struct {
		p      Promo
		amount int64
		free   int64
	}
	var cands []cand
	for _, p := range act {
		if p.Kind != PromoBXGY || p.BuyQty < 1 || p.GetQty < 1 || p.ProductID == "" {
			continue
		}
		y := p.GetProductID
		if y == "" {
			y = p.ProductID
		}
		var xQty, yQty float64
		var yIdx []int
		for i, l := range lines {
			if l.PromoID != "" || !l.BaseUnit {
				continue
			}
			if promoMatches(p.ProductID, l) {
				xQty += l.Qty
			}
			if promoMatches(y, l) {
				yQty += l.Qty
				yIdx = append(yIdx, i)
			}
		}
		var free int64
		if y == p.ProductID {
			free = int64(math.Floor(xQty+1e-9)) / (p.BuyQty + p.GetQty) * p.GetQty
		} else {
			free = min(int64(math.Floor(xQty+1e-9))/p.BuyQty*p.GetQty, int64(math.Floor(yQty+1e-9)))
		}
		if p.Limit > 0 {
			free = min(free, p.Limit)
		}
		if free <= 0 {
			continue
		}
		sort.SliceStable(yIdx, func(a, b int) bool { return res.Prices[yIdx[a]] < res.Prices[yIdx[b]] })
		left, amount := free, int64(0)
		for _, i := range yIdx {
			if left <= 0 {
				break
			}
			take := min(left, int64(math.Floor(lines[i].Qty+1e-9)))
			amount += take * res.Prices[i]
			left -= take
		}
		if amount > 0 {
			cands = append(cands, cand{p, amount, free - left})
		}
	}
	sort.SliceStable(cands, func(a, b int) bool {
		if cands[a].amount != cands[b].amount {
			return cands[a].amount > cands[b].amount
		}
		return cands[a].p.ID < cands[b].p.ID
	})
	usedProd := map[string]bool{}
	var bxgy int64
	for _, c := range cands {
		y := c.p.GetProductID
		if y == "" {
			y = c.p.ProductID
		}
		if usedProd[c.p.ProductID] || usedProd[y] {
			continue
		}
		usedProd[c.p.ProductID], usedProd[y] = true, true
		bxgy += c.amount
		res.Applied = append(res.Applied, AppliedPromo{c.p.ID, c.p.Name, c.p.Kind, c.amount, float64(c.free)})
	}
	// 3. Belanja (syarat tebus dan minimal belanja).
	spend := customTotal - float64(bxgy)
	for i, l := range lines {
		if l.PromoID == "" {
			spend += float64(res.Prices[i]) * l.Qty
		}
	}
	res.Spend = jsRoundI(math.Max(0, spend))
	// 4. Tebus murah.
	usedTebus := map[string]float64{}
	tebusSave := map[string]float64{}
	for i, l := range lines {
		if l.PromoID == "" {
			continue
		}
		p, ok := byID[l.PromoID]
		switch {
		case !ok || p.Kind != PromoTebus:
			res.Errors = append(res.Errors, "Promo tebus murah sudah tidak berlaku")
			continue
		case !promoMatches(p.ProductID, l) || !l.BaseUnit:
			res.Errors = append(res.Errors, "Produk tidak sesuai promo "+p.Name)
			continue
		case res.Spend < p.MinSpend:
			res.Errors = append(res.Errors, "Belanja belum mencapai "+FormatRupiah(float64(p.MinSpend))+" untuk "+p.Name)
			continue
		}
		limit := p.Limit
		if limit <= 0 {
			limit = 1
		}
		if usedTebus[p.ID]+l.Qty > float64(limit)+1e-9 {
			res.Errors = append(res.Errors, p.Name+" maksimal "+strconv.FormatInt(limit, 10)+" per struk")
			continue
		}
		usedTebus[p.ID] += l.Qty
		price := max(0, p.PromoPrice+l.Extra)
		if price < l.Price {
			tebusSave[p.ID] += float64(l.Price-price) * l.Qty
		}
		res.Prices[i] = price
	}
	for _, p := range act {
		if p.Kind != PromoTebus {
			continue
		}
		limit := p.Limit
		if limit <= 0 {
			limit = 1
		}
		used := int64(math.Ceil(usedTebus[p.ID] - 1e-9))
		res.Offers = append(res.Offers, TebusOffer{p.ID, p.Name, p.ProductID, p.PromoPrice, p.MinSpend, limit, used, res.Spend >= p.MinSpend})
		if q, ok := usedTebus[p.ID]; ok {
			res.Applied = append(res.Applied, AppliedPromo{p.ID, p.Name, p.Kind, jsRoundI(tebusSave[p.ID]), q})
		}
	}
	// 5. Diskon minimal belanja (satu, yang terbesar).
	var best *Promo
	var bestAmt int64
	for i := range act {
		p := act[i]
		if p.Kind != PromoMinSpend || res.Spend < p.MinSpend || res.Spend <= 0 {
			continue
		}
		var amt int64
		if p.DiscountType == "PERCENT" {
			amt = int64(math.Floor(float64(res.Spend) * float64(p.DiscountValue) / 100))
			if p.MaxDiscount > 0 {
				amt = min(amt, p.MaxDiscount)
			}
		} else {
			amt = p.DiscountValue
		}
		amt = min(max(amt, 0), res.Spend)
		if amt > bestAmt {
			best, bestAmt = &act[i], amt
		}
	}
	res.PromoDiscount = bxgy
	if best != nil {
		res.PromoDiscount += bestAmt
		res.Applied = append(res.Applied, AppliedPromo{best.ID, best.Name, best.Kind, bestAmt, 0})
	}
	return res
}
