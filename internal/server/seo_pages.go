package server

import (
	"encoding/json"
	"html"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"posgo/internal/content"
	"posgo/internal/core"
)

// SEO halaman publik: judul, deskripsi, canonical, Open Graph/Twitter, JSON-LD, dan isi HTML yang bisa
// dibaca mesin pencari sebelum JavaScript berjalan. Nilainya sama dengan generateMetadata di versi Next.

const defaultDescription = "Aplikasi kasir (POS) untuk toko dengan banyak peran: owner, admin, manager, kasir, dan gudang."

type seoMeta struct {
	title, description, canonical string
	og                            bool
	image                         string
	noindex                       bool
	ld                            []any
}

func esc(s string) string { return html.EscapeString(s) }

func (m seoMeta) head(base, brand string, logo *string) string {
	var b strings.Builder
	b.WriteString("<title>" + esc(m.title) + "</title>")
	desc := m.description
	if desc == "" {
		desc = defaultDescription
	}
	b.WriteString(`<meta name="description" content="` + esc(desc) + `" />`)
	if m.noindex {
		b.WriteString(`<meta name="robots" content="noindex" />`)
	}
	abs := ""
	if m.canonical != "" {
		abs = base + m.canonical
		if m.canonical == "/" {
			abs = base
		}
		b.WriteString(`<link rel="canonical" href="` + esc(abs) + `" />`)
	}
	if m.og {
		b.WriteString(`<meta property="og:title" content="` + esc(m.title) + `" />`)
		if m.description != "" {
			b.WriteString(`<meta property="og:description" content="` + esc(m.description) + `" />`)
		}
		b.WriteString(`<meta property="og:url" content="` + esc(abs) + `" />`)
		b.WriteString(`<meta property="og:site_name" content="` + esc(brand) + `" />`)
		if m.image != "" {
			b.WriteString(`<meta property="og:image" content="` + esc(m.image) + `" />`)
		}
		b.WriteString(`<meta property="og:type" content="website" />`)
		card := "summary"
		if m.image != "" {
			card = "summary_large_image"
		}
		b.WriteString(`<meta name="twitter:card" content="` + card + `" />`)
		b.WriteString(`<meta name="twitter:title" content="` + esc(m.title) + `" />`)
		if m.description != "" {
			b.WriteString(`<meta name="twitter:description" content="` + esc(m.description) + `" />`)
		}
		if m.image != "" {
			b.WriteString(`<meta name="twitter:image" content="` + esc(m.image) + `" />`)
		}
	}
	if logo != nil && *logo != "" {
		b.WriteString(`<link rel="icon" href="` + esc(*logo) + `" />`)
	}
	for _, o := range m.ld {
		// json.Marshal meng-escape <, >, & sehingga aman di dalam <script>.
		if j, err := json.Marshal(o); err == nil {
			b.WriteString(`<script type="application/ld+json">` + string(j) + `</script>`)
		}
	}
	return b.String()
}

// rupiahID: format Intl id-ID (spasi tak-putus setelah "Rp"), sama dengan versi Next.
func rupiahID(n int64) string {
	return strings.Replace(core.FormatRupiah(float64(n)), "Rp ", "Rp ", 1)
}

// cldImage: varian Cloudinary yang diperkecil (sama dengan lib/landing.ts).
func cldImage(u string, width int) string {
	const marker = "/image/upload/"
	i := strings.Index(u, marker)
	if i < 0 {
		return u
	}
	return u[:i+len(marker)] + "f_auto,q_auto,c_limit,w_" + itoa(width) + "/" + u[i+len(marker):]
}

type faq struct{ q, a string }

func pricingFAQ(plans []core.Plan, trialDays int) []faq {
	var free *core.Plan
	pcts := map[int64]bool{}
	for i := range plans {
		if plans[i].IsFree && free == nil {
			free = &plans[i]
		}
		if !plans[i].IsFree && plans[i].YearlyDiscount > 0 {
			pcts[plans[i].YearlyDiscount] = true
		}
	}
	after := "Pilih paket di Pengaturan › Langganan untuk tetap memakai semua fitur."
	if free != nil {
		after = "Kalau belum berlangganan, usaha otomatis pindah ke paket " + free.Name + " dan tetap bisa berjualan dengan batas paket itu. Data tidak dihapus."
	}
	out := []faq{
		{"Apakah ada masa coba?", "Ya. Setiap usaha baru mendapat trial " + itoa(trialDays) + " hari dengan semua fitur paket tertinggi, tanpa perlu membayar di depan."},
		{"Apa yang terjadi setelah trial selesai?", after},
		{"Harga dihitung per apa?", "Harga paket berlaku per usaha (toko atau cabang) per bulan. Punya beberapa cabang? Pilih jumlah cabang saat membayar; totalnya harga paket dikali jumlah cabang."},
		{"Kalau memperpanjang, apakah jumlah pengguna bertambah?", "Tidak. Memperpanjang menambah masa aktif saja. Jumlah pengguna dan produk mengikuti batas paket yang dipilih; naikkan paket bila butuh lebih banyak."},
		{"Bagaimana cara membayar?", "Owner atau Admin membayar dari menu Pengaturan › Langganan. Paket langsung aktif setelah pembayaran diterima."},
	}
	if len(pcts) > 0 {
		list := []int64{}
		for p := range pcts {
			list = append(list, p)
		}
		sort.Slice(list, func(i, j int) bool { return list[i] < list[j] })
		r := itoa(int(list[0])) + "%"
		if len(list) > 1 {
			r = itoa(int(list[0])) + "–" + itoa(int(list[len(list)-1])) + "%"
		}
		y := faq{"Ada potongan untuk bayar tahunan?", "Ada. Bayar 12 bulan sekaligus hemat " + r + " (tergantung paket)."}
		out = append(out[:3], append([]faq{y}, out[3:]...)...)
	}
	return out
}

// publicSEO: (head, body, true) untuk halaman publik yang boleh diindeks; false untuk halaman lain.
func (s *Server) publicSEO(c *gin.Context, p, brand string) (string, string, bool) {
	b := s.store.Brand()
	base := publicBaseURL(c)
	fill := func(t string) string { return strings.ReplaceAll(t, "{brand}", brand) }
	var m seoMeta
	var body strings.Builder
	h1 := func(t string) { body.WriteString("<h1>" + esc(t) + "</h1>") }
	para := func(t string) {
		if t != "" {
			body.WriteString("<p>" + esc(t) + "</p>")
		}
	}
	link := func(href, t string) { body.WriteString(`<li><a href="` + esc(href) + `">` + esc(t) + "</a></li>") }
	nav := func() {
		body.WriteString("<ul>")
		link("/", brand)
		link("/harga", "Harga")
		link("/panduan", "Panduan")
		link("/unduh", "Unduh aplikasi")
		link("/kontak", "Kontak")
		link("/privasi", "Kebijakan Privasi")
		link("/syarat", "Syarat Layanan")
		body.WriteString("</ul>")
	}

	switch {
	case p == "/":
		land := s.store.LandingPublic()
		if land["enabled"] != true {
			return "", "", false
		}
		seo, hero := mapOfAny(land["seo"]), mapOfAny(land["hero"])
		str := func(m map[string]any, k string) string { v, _ := m[k].(string); return v }
		m = seoMeta{title: fill(str(seo, "title")), description: fill(str(seo, "description")), canonical: "/", og: true}
		if m.title == "" {
			m.title = brand
		}
		img := str(seo, "image")
		if img == "" {
			img = str(hero, "image")
		}
		if img != "" {
			m.image = cldImage(img, 1200)
		}
		h1(fill(str(hero, "title")))
		para(fill(str(hero, "subtitle")))
		para(m.description)
		nav()
	case p == "/harga":
		plans, _ := s.store.ListPlans(true)
		var paid []int64
		hasFree := false
		for _, pl := range plans {
			if pl.IsFree {
				hasFree = true
			} else if pl.PriceMonthly > 0 {
				paid = append(paid, pl.PriceMonthly)
			}
		}
		rng := ""
		if len(paid) > 0 {
			minP, maxP := paid[0], paid[0]
			for _, v := range paid {
				minP, maxP = min(minP, v), max(maxP, v)
			}
			rng = rupiahID(minP)
			if minP != maxP {
				rng += "–" + rupiahID(maxP)
			}
			m.title = "Harga aplikasi kasir " + brand + ": mulai " + rupiahID(minP) + "/bulan"
		} else {
			m.title = "Harga aplikasi kasir " + brand
		}
		d := "Paket aplikasi kasir " + brand + " untuk UMKM"
		if hasFree {
			d += ", ada paket gratis"
		}
		if rng != "" {
			d += ", paket berbayar " + rng + " per usaha per bulan"
		}
		m.description = d + ". Coba semua fitur " + itoa(s.store.TrialDays()) + " hari."
		m.canonical, m.og = "/harga", true

		type spec struct {
			Type     string `json:"@type"`
			Price    int64  `json:"price"`
			Currency string `json:"priceCurrency"`
			Unit     string `json:"unitText"`
		}
		type offer struct {
			Type     string `json:"@type"`
			Name     string `json:"name"`
			Price    string `json:"price"`
			Currency string `json:"priceCurrency"`
			URL      string `json:"url"`
			Spec     *spec  `json:"priceSpecification,omitempty"`
		}
		offers := []offer{}
		body.WriteString("<h1>" + esc(m.title) + "</h1>")
		para(m.description)
		body.WriteString("<ul>")
		for _, pl := range plans {
			o := offer{Type: "Offer", Name: pl.Name, Price: "0", Currency: "IDR", URL: base + "/harga"}
			price := "Gratis"
			if !pl.IsFree {
				o.Price = itoaPlain(pl.PriceMonthly)
				o.Spec = &spec{"UnitPriceSpecification", pl.PriceMonthly, "IDR", "bulan per usaha"}
				price = rupiahID(pl.PriceMonthly) + " per usaha per bulan"
			}
			offers = append(offers, o)
			body.WriteString("<li><strong>" + esc(pl.Name) + "</strong>: " + esc(price) + ". " + esc(pl.Tagline) + "</li>")
		}
		body.WriteString("</ul>")
		type answer struct {
			Type string `json:"@type"`
			Text string `json:"text"`
		}
		type question struct {
			Type   string `json:"@type"`
			Name   string `json:"name"`
			Answer answer `json:"acceptedAnswer"`
		}
		qs := []question{}
		body.WriteString("<h2>Pertanyaan umum</h2>")
		for _, f := range pricingFAQ(plans, s.store.TrialDays()) {
			qs = append(qs, question{"Question", f.q, answer{"Answer", f.a}})
			body.WriteString("<h3>" + esc(f.q) + "</h3><p>" + esc(f.a) + "</p>")
		}
		m.ld = []any{
			struct {
				Ctx      string  `json:"@context"`
				Type     string  `json:"@type"`
				Name     string  `json:"name"`
				Category string  `json:"applicationCategory"`
				OS       string  `json:"operatingSystem"`
				URL      string  `json:"url"`
				Offers   []offer `json:"offers"`
			}{"https://schema.org", "SoftwareApplication", brand, "BusinessApplication", "Web, Android", base + "/harga", offers},
			struct {
				Ctx  string     `json:"@context"`
				Type string     `json:"@type"`
				Main []question `json:"mainEntity"`
			}{"https://schema.org", "FAQPage", qs},
		}
		nav()
	case p == "/panduan":
		g := s.store.GuidePublic()
		m = seoMeta{title: fill(g.Title), description: fill(g.Intro), canonical: "/panduan"}
		h1(m.title)
		para(m.description)
		body.WriteString("<ul>")
		for _, a := range g.Articles {
			if guidePublic(a) {
				body.WriteString(`<li><a href="/panduan/` + esc(url.PathEscape(a.Slug)) + `">` + esc(fill(a.Title)) + "</a> " + esc(fill(a.Summary)) + "</li>")
			}
		}
		body.WriteString("</ul>")
	case strings.HasPrefix(p, "/panduan/") && strings.Count(p, "/") == 2:
		slug, _ := url.PathUnescape(strings.TrimPrefix(p, "/panduan/"))
		g := s.store.GuidePublic()
		var art *content.GuideArticle
		for i := range g.Articles {
			if g.Articles[i].Slug == slug {
				art = &g.Articles[i]
				break
			}
		}
		if art == nil {
			m = seoMeta{title: "Panduan tidak ditemukan | " + brand, noindex: true}
			return m.head(base, brand, b.LogoURL), "", true
		}
		t := []rune(fill(art.Title) + " | Panduan " + brand)
		if len(t) > 90 {
			t = t[:90]
		}
		m = seoMeta{title: string(t) + " | " + brand, description: fill(art.Summary), canonical: "/panduan/" + url.PathEscape(art.Slug)}
		h1(fill(art.Title))
		para(m.description)
		for _, line := range strings.Split(fill(art.Body), "\n") {
			line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#-*0123456789. "))
			para(line)
		}
		body.WriteString(`<p><a href="/panduan">Semua panduan</a></p>`)
	case p == "/kontak":
		ct := s.store.PlatformContact()
		m = seoMeta{title: "Kontak · " + brand, description: "Hubungi tim " + brand + " lewat WhatsApp, email, atau media sosial.", canonical: "/kontak"}
		h1("Kontak " + brand)
		para(m.description)
		body.WriteString("<ul>")
		org := map[string]any{"@context": "https://schema.org", "@type": "Organization", "name": brand, "url": base}
		var same []string
		point := map[string]any{"@type": "ContactPoint", "contactType": "customer support", "availableLanguage": "Indonesian"}
		for _, x := range []struct{ k, label, href string }{
			{"whatsapp", "WhatsApp", "https://wa.me/"}, {"phone", "Telepon", "tel:"}, {"email", "Email", "mailto:"},
			{"instagram", "Instagram", ""}, {"tiktok", "TikTok", ""}, {"youtube", "YouTube", ""}, {"facebook", "Facebook", ""},
		} {
			v := ct[x.k]
			if v == "" {
				continue
			}
			link(x.href+v, x.label+": "+v)
			switch x.k {
			case "whatsapp":
				point["telephone"] = "+" + v
			case "phone":
				if point["telephone"] == nil {
					point["telephone"] = v
				}
			case "email":
				point["email"] = v
			default:
				same = append(same, v)
			}
		}
		body.WriteString("</ul>")
		if a := ct["address"]; a != "" {
			para("Alamat: " + a)
			org["address"] = a
		}
		if len(point) > 3 {
			org["contactPoint"] = point
		}
		if len(same) > 0 {
			org["sameAs"] = same
		}
		m.ld = []any{org}
		nav()
	case p == "/privasi":
		m = seoMeta{title: "Kebijakan Privasi · " + brand, canonical: "/privasi"}
		h1("Kebijakan Privasi")
		nav()
	case p == "/syarat":
		m = seoMeta{title: "Syarat Layanan · " + brand, canonical: "/syarat"}
		h1("Syarat Layanan")
		nav()
	case p == "/hapus-akun":
		m = seoMeta{title: "Hapus akun · " + brand, description: "Cara meminta penghapusan akun dan data " + brand + " dari web atau aplikasi HP.", canonical: "/hapus-akun"}
		h1("Hapus akun " + brand)
		para(m.description)
		nav()
	case p == "/penguji":
		m = seoMeta{title: "Jadi penguji aplikasi · " + brand, description: "Bantu uji aplikasi kasir " + brand + " di Google Play: gabung grup penguji, ketuk Jadi penguji, lalu pasang aplikasinya.", canonical: "/penguji"}
		h1("Jadi penguji aplikasi " + brand)
		para(m.description)
		nav()
	case p == "/unduh":
		m = seoMeta{title: "Unduh aplikasi · " + brand, description: "Aplikasi kasir dan antrean " + brand + " untuk HP dan tablet Android dan iPhone/iPad.", canonical: "/unduh"}
		h1(m.title)
		para(m.description)
		nav()
	default:
		return "", "", false
	}
	out := `<div class="mx-auto max-w-3xl px-4 py-10">` + body.String() + `</div>`
	return m.head(base, brand, b.LogoURL), out, true
}

// guidePublic: artikel yang terlihat tanpa login (sama dengan visibleTo(a, null) di lib/guide).
func guidePublic(a content.GuideArticle) bool {
	if len(a.Roles) == 0 {
		return true
	}
	for _, r := range a.Roles {
		if r != "SUPERADMIN" {
			return true
		}
	}
	return false
}

func itoaPlain(n int64) string { return strconv.FormatInt(n, 10) }
