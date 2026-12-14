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

// Gambar pratinjau bawaan (1200x630) untuk WhatsApp, Facebook, X, dan hasil pencarian, dipakai bila halaman tidak punya gambar sendiri.
const (
	defaultOGImage    = "/landing/og.jpg"
	defaultOGImageAlt = "Tampilan menu Kasir aplikasi ARVEPoS"
)

type seoMeta struct {
	title, description, canonical string
	og                            bool
	ogType                        string // bawaan "website"
	image, imageAlt               string // kosong: gambar bawaan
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
		b.WriteString(`<meta property="og:locale" content="id_ID" />`)
		img, alt := m.image, m.imageAlt
		if img == "" {
			img = base + defaultOGImage
			alt = strings.ReplaceAll(defaultOGImageAlt, "ARVEPoS", brand)
			b.WriteString(`<meta property="og:image:width" content="1200" /><meta property="og:image:height" content="630" />`)
			b.WriteString(`<meta property="og:image:type" content="image/jpeg" />`)
		}
		b.WriteString(`<meta property="og:image" content="` + esc(img) + `" />`)
		if alt != "" {
			b.WriteString(`<meta property="og:image:alt" content="` + esc(alt) + `" />`)
		}
		typ := m.ogType
		if typ == "" {
			typ = "website"
		}
		b.WriteString(`<meta property="og:type" content="` + typ + `" />`)
		b.WriteString(`<meta name="twitter:card" content="summary_large_image" />`)
		b.WriteString(`<meta name="twitter:title" content="` + esc(m.title) + `" />`)
		if m.description != "" {
			b.WriteString(`<meta name="twitter:description" content="` + esc(m.description) + `" />`)
		}
		b.WriteString(`<meta name="twitter:image" content="` + esc(img) + `" />`)
		if alt != "" {
			b.WriteString(`<meta name="twitter:image:alt" content="` + esc(alt) + `" />`)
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

// ld: objek JSON-LD schema.org (urutan kunci tidak penting bagi mesin pencari).
type ld = map[string]any

// planOffers: paket aktif sebagai Offer schema.org, harga sama dengan halaman Harga.
func planOffers(plans []core.Plan, base string) []any {
	out := []any{}
	for _, pl := range plans {
		o := ld{"@type": "Offer", "name": pl.Name, "price": "0", "priceCurrency": "IDR", "url": base + "/harga"}
		if !pl.IsFree {
			o["price"] = itoaPlain(pl.PriceMonthly)
			o["priceSpecification"] = ld{"@type": "UnitPriceSpecification", "price": pl.PriceMonthly, "priceCurrency": "IDR", "unitText": "bulan per usaha"}
		}
		out = append(out, o)
	}
	return out
}

// faqLD: FAQPage dari pertanyaan yang memang tampil di halaman.
func faqLD(items []faq) ld {
	qs := []any{}
	for _, f := range items {
		qs = append(qs, ld{"@type": "Question", "name": f.q, "acceptedAnswer": ld{"@type": "Answer", "text": f.a}})
	}
	return ld{"@context": "https://schema.org", "@type": "FAQPage", "mainEntity": qs}
}

// organizationLD: identitas brand untuk panel pengetahuan Google dan asisten AI. Kontak dan akun sosial dari Super Admin › Kontak.
func (s *Server) organizationLD(base, brand string) ld {
	logo := base + "/brand/icon-512.png"
	if l := s.store.Brand().LogoURL; l != nil && strings.HasPrefix(*l, "https://") {
		logo = *l
	}
	org := ld{"@context": "https://schema.org", "@type": "Organization", "@id": base + "/#organization", "name": brand, "url": base + "/", "logo": logo}
	ct := s.store.PlatformContact()
	point := ld{"@type": "ContactPoint", "contactType": "customer support", "availableLanguage": "Indonesian"}
	var same []string
	for _, k := range []string{"whatsapp", "phone", "email", "instagram", "tiktok", "youtube", "facebook"} {
		v := ct[k]
		if v == "" {
			continue
		}
		switch k {
		case "whatsapp":
			point["telephone"] = "+" + strings.TrimPrefix(v, "+")
		case "phone":
			if point["telephone"] == nil {
				point["telephone"] = v
			}
		case "email":
			point["email"] = v
		default:
			if strings.HasPrefix(v, "https://") {
				same = append(same, v)
			}
		}
	}
	if a := ct["address"]; a != "" {
		org["address"] = a
	}
	if len(point) > 3 {
		org["contactPoint"] = point
	}
	if len(same) > 0 {
		org["sameAs"] = same
	}
	return org
}

func breadcrumbLD(base string, items ...[2]string) ld {
	list := []any{}
	for i, it := range items {
		list = append(list, ld{"@type": "ListItem", "position": i + 1, "name": it[0], "item": base + it[1]})
	}
	return ld{"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": list}
}

// publicSEO: head dan isi HTML untuk halaman publik. status 0: bukan halaman publik (seoFor yang menangani);
// 404: alamat publik yang tidak ada (mis. panduan yang sudah dihapus), supaya tidak terindeks sebagai halaman kosong.
func (s *Server) publicSEO(c *gin.Context, p, brand string) (string, string, int) {
	b := s.store.Brand()
	base := publicBaseURL(c)
	trial := itoa(s.store.TrialDays())
	fill := func(t string) string {
		return strings.ReplaceAll(strings.ReplaceAll(t, "{brand}", brand), core.TrialPlaceholder, trial)
	}
	var m seoMeta
	var body strings.Builder
	h1 := func(t string) { body.WriteString("<h1>" + esc(t) + "</h1>") }
	h2 := func(t string) {
		if t != "" {
			body.WriteString("<h2>" + esc(t) + "</h2>")
		}
	}
	para := func(t string) {
		if t != "" {
			body.WriteString("<p>" + esc(t) + "</p>")
		}
	}
	link := func(href, t string) { body.WriteString(`<li><a href="` + esc(href) + `">` + esc(t) + "</a></li>") }
	nav := func() {
		body.WriteString(`<nav aria-label="Menu situs"><ul>`)
		link("/", brand)
		link("/harga", "Harga")
		link("/panduan", "Panduan")
		link("/unduh", "Unduh aplikasi")
		link("/register", "Daftar gratis")
		link("/kontak", "Kontak")
		link("/privasi", "Kebijakan Privasi")
		link("/syarat", "Syarat Layanan")
		link("/refund", "Kebijakan Refund")
		link("/faq", "FAQ")
		body.WriteString("</ul></nav>")
	}
	str := func(m map[string]any, k string) string { v, _ := m[k].(string); return v }
	list := func(v any) []map[string]any {
		arr, _ := v.([]any)
		out := []map[string]any{}
		for _, x := range arr {
			if mm := mapOfAny(x); len(mm) > 0 {
				out = append(out, mm)
			}
		}
		return out
	}
	shown := func(sec map[string]any) bool { v, ok := sec["show"].(bool); return len(sec) > 0 && (!ok || v) }

	switch {
	case p == "/":
		land := s.store.LandingPublic()
		if land["enabled"] != true {
			return "", "", 0
		}
		seo, hero := mapOfAny(land["seo"]), mapOfAny(land["hero"])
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
		body.WriteString(`<p><a href="/register">` + esc(fill(str(hero, "primaryLabel"))) + `</a></p>`)

		// Isi bagian halaman utama sebagai teks biasa, urut seperti di layar, untuk mesin pencari dan asisten AI
		// yang tidak menjalankan JavaScript.
		var faqs []faq
		for _, key := range core.NormalizeOrder(land["order"]) {
			sec := mapOfAny(land[key])
			if !shown(sec) {
				continue
			}
			switch key {
			case "businessTypes", "features", "steps":
				h2(fill(str(sec, "title")))
				para(fill(str(sec, "subtitle")))
				if key == "steps" {
					body.WriteString("<ol>")
				} else {
					body.WriteString("<ul>")
				}
				for _, it := range list(sec["items"]) {
					name := str(it, "name")
					if name == "" {
						name = str(it, "title")
					}
					body.WriteString("<li><strong>" + esc(fill(name)) + "</strong>")
					if d := fill(str(it, "description")); d != "" {
						body.WriteString(": " + esc(d))
					}
					if pts, _ := it["points"].([]any); len(pts) > 0 {
						body.WriteString("<ul>")
						for _, pt := range pts {
							if t, _ := pt.(string); t != "" {
								body.WriteString("<li>" + esc(fill(t)) + "</li>")
							}
						}
						body.WriteString("</ul>")
					}
					body.WriteString("</li>")
				}
				if key == "steps" {
					body.WriteString("</ol>")
				} else {
					body.WriteString("</ul>")
				}
			case "pricing":
				h2(fill(str(sec, "title")))
				para(fill(str(sec, "subtitle")))
				body.WriteString(`<p><a href="/harga">Lihat semua paket dan harga</a></p>`)
			case "about":
				h2(fill(str(sec, "title")))
				for _, line := range strings.Split(fill(str(sec, "body")), "\n") {
					para(strings.TrimSpace(line))
				}
			case "faq":
				h2(fill(str(sec, "title")))
				for _, it := range list(sec["items"]) {
					q, a := fill(str(it, "q")), fill(str(it, "a"))
					if q == "" || a == "" {
						continue
					}
					faqs = append(faqs, faq{q, a})
					body.WriteString("<h3>" + esc(q) + "</h3><p>" + esc(a) + "</p>")
				}
			case "cta":
				h2(fill(str(sec, "title")))
				para(fill(str(sec, "subtitle")))
			}
		}
		nav()

		plans, _ := s.store.ListPlans(true)
		app := ld{
			"@context": "https://schema.org", "@type": "SoftwareApplication", "name": brand, "url": base + "/",
			"applicationCategory": "BusinessApplication", "applicationSubCategory": "Aplikasi kasir (POS)",
			"operatingSystem": "Web, Android", "inLanguage": "id-ID", "image": base + defaultOGImage,
			"publisher": ld{"@id": base + "/#organization"},
		}
		if m.description != "" {
			app["description"] = m.description
		}
		if offers := planOffers(plans, base); len(offers) > 0 {
			app["offers"] = offers
		}
		m.ld = []any{
			s.organizationLD(base, brand),
			ld{"@context": "https://schema.org", "@type": "WebSite", "@id": base + "/#website", "name": brand, "url": base + "/",
				"inLanguage": "id-ID", "publisher": ld{"@id": base + "/#organization"}},
			app,
		}
		if len(faqs) > 0 {
			m.ld = append(m.ld, faqLD(faqs))
		}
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
		m.description = d + ". Coba semua fitur " + trial + " hari."
		m.canonical, m.og = "/harga", true

		body.WriteString("<h1>" + esc(m.title) + "</h1>")
		para(m.description)
		body.WriteString("<ul>")
		for _, pl := range plans {
			price := "Gratis"
			if !pl.IsFree {
				price = rupiahID(pl.PriceMonthly) + " per usaha per bulan"
			}
			body.WriteString("<li><strong>" + esc(pl.Name) + "</strong>: " + esc(price) + ". " + esc(pl.Tagline) + "</li>")
		}
		body.WriteString("</ul>")
		h2("Pertanyaan umum")
		faqs := pricingFAQ(plans, s.store.TrialDays())
		for _, f := range faqs {
			body.WriteString("<h3>" + esc(f.q) + "</h3><p>" + esc(f.a) + "</p>")
		}
		m.ld = []any{
			ld{"@context": "https://schema.org", "@type": "SoftwareApplication", "name": brand, "applicationCategory": "BusinessApplication",
				"operatingSystem": "Web, Android", "url": base + "/harga", "offers": planOffers(plans, base)},
			faqLD(faqs),
			breadcrumbLD(base, [2]string{brand, "/"}, [2]string{"Harga", "/harga"}),
		}
		nav()
	case p == "/panduan":
		g := s.store.GuidePublic()
		m = seoMeta{title: fill(g.Title), description: fill(g.Intro), canonical: "/panduan", og: true}
		h1(m.title)
		para(m.description)
		body.WriteString("<ul>")
		for _, a := range g.Articles {
			if guidePublic(a) {
				body.WriteString(`<li><a href="/panduan/` + esc(url.PathEscape(a.Slug)) + `">` + esc(fill(a.Title)) + "</a> " + esc(fill(a.Summary)) + "</li>")
			}
		}
		body.WriteString("</ul>")
		m.ld = []any{breadcrumbLD(base, [2]string{brand, "/"}, [2]string{"Panduan", "/panduan"})}
		nav()
	case strings.HasPrefix(p, "/panduan/") && strings.Count(p, "/") == 2:
		slug, _ := url.PathUnescape(strings.TrimPrefix(p, "/panduan/"))
		g := s.store.GuidePublic()
		var art *content.GuideArticle
		for i := range g.Articles {
			if g.Articles[i].Slug == slug && guidePublic(g.Articles[i]) {
				art = &g.Articles[i]
				break
			}
		}
		if art == nil {
			m = seoMeta{title: "Panduan tidak ditemukan | " + brand, noindex: true}
			return m.head(base, brand, b.LogoURL), "", 404
		}
		m = seoMeta{title: guideArticleTitle(fill(art.Title), brand), description: fill(art.Summary),
			canonical: "/panduan/" + url.PathEscape(art.Slug), og: true, ogType: "article"}
		h1(fill(art.Title))
		para(m.description)
		for _, line := range strings.Split(fill(art.Body), "\n") {
			line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#-*0123456789. "))
			para(line)
		}
		body.WriteString(`<p><a href="/panduan">Semua panduan</a></p>`)
		m.ld = []any{
			ld{"@context": "https://schema.org", "@type": "TechArticle", "headline": fill(art.Title), "description": m.description,
				"inLanguage": "id-ID", "url": base + m.canonical, "mainEntityOfPage": base + m.canonical,
				"about": ld{"@type": "SoftwareApplication", "name": brand}, "publisher": ld{"@type": "Organization", "name": brand, "url": base + "/"}},
			breadcrumbLD(base, [2]string{brand, "/"}, [2]string{"Panduan", "/panduan"}, [2]string{fill(art.Title), m.canonical}),
		}
		nav()
	case p == "/kontak":
		ct := s.store.PlatformContact()
		m = seoMeta{title: "Kontak · " + brand, description: "Hubungi tim " + brand + " lewat WhatsApp, email, atau media sosial untuk tanya aplikasi kasir dan langganan.", canonical: "/kontak", og: true}
		h1("Kontak " + brand)
		para(m.description)
		body.WriteString("<ul>")
		for _, x := range []struct{ k, label, href string }{
			{"whatsapp", "WhatsApp", "https://wa.me/"}, {"phone", "Telepon", "tel:"}, {"email", "Email", "mailto:"},
			{"instagram", "Instagram", ""}, {"tiktok", "TikTok", ""}, {"youtube", "YouTube", ""}, {"facebook", "Facebook", ""},
		} {
			if v := ct[x.k]; v != "" {
				link(x.href+v, x.label+": "+v)
			}
		}
		body.WriteString("</ul>")
		if a := ct["address"]; a != "" {
			para("Alamat: " + a)
		}
		m.ld = []any{s.organizationLD(base, brand)}
		nav()
	case p == "/privasi":
		m = seoMeta{title: "Kebijakan Privasi · " + brand, description: "Cara " + brand + " mengumpulkan, memakai, dan melindungi data pengguna dan data usaha di aplikasi kasir.", canonical: "/privasi", og: true}
		h1("Kebijakan Privasi")
		para(m.description)
		nav()
	case p == "/syarat":
		m = seoMeta{title: "Syarat Layanan · " + brand, description: "Syarat dan ketentuan memakai layanan aplikasi kasir " + brand + ", termasuk langganan dan pembayaran.", canonical: "/syarat", og: true}
		h1("Syarat Layanan")
		para(m.description)
		nav()
	case p == "/refund":
		m = seoMeta{title: "Kebijakan Refund · " + brand, description: "Kapan pembayaran langganan " + brand + " bisa dikembalikan, cara mengajukan refund, dan berapa lama prosesnya.", canonical: "/refund", og: true}
		h1("Kebijakan Refund")
		para(m.description)
		nav()
	case p == "/faq":
		m = seoMeta{title: "FAQ · " + brand, description: "Jawaban pertanyaan umum tentang aplikasi kasir " + brand + ": trial, paket, pembayaran, refund, data, dan bantuan.", canonical: "/faq", og: true}
		h1("Pertanyaan umum (FAQ)")
		para(m.description)
		nav()
	case p == "/hapus-akun":
		m = seoMeta{title: "Hapus akun · " + brand, description: "Cara meminta penghapusan akun dan data " + brand + " dari web atau aplikasi HP.", canonical: "/hapus-akun", og: true}
		h1("Hapus akun " + brand)
		para(m.description)
		nav()
	case p == "/penguji":
		m = seoMeta{title: "Jadi penguji aplikasi · " + brand, description: "Bantu uji aplikasi kasir " + brand + " di Google Play: gabung grup penguji, ketuk Jadi penguji, lalu pasang aplikasinya.", canonical: "/penguji", og: true}
		h1("Jadi penguji aplikasi " + brand)
		para(m.description)
		nav()
	case p == "/unduh":
		stores := core.StoreLinks()
		play, _ := stores["play"].(string)
		appStore, _ := stores["appStore"].(string)
		where := []string{}
		if play != "" || core.AndroidDownload() != nil {
			where = append(where, "HP dan tablet Android")
		}
		if appStore != "" {
			where = append(where, "iPhone dan iPad")
		}
		d := "Aplikasi kasir dan antrean " + brand
		if len(where) > 0 {
			d += " untuk " + strings.Join(where, " serta ")
		}
		m = seoMeta{title: "Unduh aplikasi · " + brand, description: d + ". Kasir tetap jalan walau internet mati, cetak struk ke printer Bluetooth, dan scan barcode dengan kamera.", canonical: "/unduh", og: true}
		h1(brand + " di HP dan tablet")
		para(m.description)
		body.WriteString("<ul>")
		if play != "" {
			link(play, "Unduh di Google Play")
		}
		if appStore != "" {
			link(appStore, "Unduh di App Store")
		}
		body.WriteString("</ul>")
		nav()
	default:
		return "", "", 0
	}
	out := `<div class="mx-auto max-w-3xl px-4 py-10">` + body.String() + `</div>`
	return m.head(base, brand, b.LogoURL), out, 200
}

// guideArticleTitle: judul artikel panduan, sama dengan useArticleTitle di web/src/pages/public/panduan-artikel.tsx.
func guideArticleTitle(title, brand string) string {
	t := []rune(title)
	if len(t) > 70 {
		t = append(t[:69], '…')
	}
	return string(t) + " · Panduan " + brand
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
