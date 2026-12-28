package core

import (
	"encoding/json"
	"regexp"
	"strings"

	"posgo/internal/content"
)

// Padanan lib/landing.ts dan lib/guide.ts: membaca, memeriksa, dan menyimpan isi halaman utama dan panduan.

func defaultLanding() map[string]any {
	var def map[string]any
	_ = json.Unmarshal(content.DefaultLanding, &def)
	return def
}

// Landing: setiap bagian dibaca terpisah; bagian yang rusak atau belum ada memakai isi bawaan.
func (s *Store) Landing() map[string]any {
	out := defaultLanding()
	raw := s.Setting("landing")
	var stored map[string]any
	if raw != "" && json.Unmarshal([]byte(raw), &stored) == nil && stored != nil {
		for _, fld := range LandingSchema {
			sv, has := stored[fld.Key]
			if !has {
				continue
			}
			value := sv
			if dm, ok := out[fld.Key].(map[string]any); ok {
				merged := map[string]any{}
				for k, v := range dm {
					merged[k] = v
				}
				if sm, ok := sv.(map[string]any); ok {
					for k, v := range sm {
						merged[k] = v
					}
				}
				value = merged
			}
			if parsed, is := fld.S.parse(value, nil); is == nil {
				out[fld.Key] = parsed
			}
		}
	}
	out["order"] = NormalizeOrder(out["order"])
	return out
}

// NormalizeOrder: urutan bagian tanpa duplikat; bagian yang belum ada ditambahkan di akhir.
func NormalizeOrder(v any) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(s string) {
		if contains(content.SectionKeys, s) && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	switch arr := v.(type) {
	case []any:
		for _, x := range arr {
			if s, ok := x.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, s := range arr {
			add(s)
		}
	}
	for _, k := range content.SectionKeys {
		add(k)
	}
	return out
}

func mapOf(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}

func strOf(v any) string {
	s, _ := v.(string)
	return s
}

func listOf(v any) []any {
	a, _ := v.([]any)
	return a
}

func LandingImages(c map[string]any) []string {
	var out []string
	add := func(v any) {
		if s := strOf(v); s != "" {
			out = append(out, s)
		}
	}
	add(mapOf(c["seo"])["image"])
	add(mapOf(c["hero"])["image"])
	add(mapOf(c["about"])["image"])
	for _, it := range listOf(mapOf(c["businessTypes"])["items"]) {
		add(mapOf(it)["image"])
	}
	for _, it := range listOf(mapOf(c["showcase"])["items"]) {
		add(mapOf(it)["image"])
	}
	for _, it := range listOf(mapOf(c["testimonials"])["items"]) {
		add(mapOf(it)["photo"])
	}
	return out
}

func NormalizeWhatsapp(raw string) string {
	d := nonDigit.ReplaceAllString(raw, "")
	if d == "" {
		return ""
	}
	if strings.HasPrefix(d, "0") {
		return "62" + d[1:]
	}
	return d
}

var landingPartLabel = map[string]string{"enabled": "Pengaturan", "theme": "Tema", "accent": "Warna aksen", "order": "Urutan", "seo": "Mesin pencari",
	"nav": "Menu atas", "hero": "Bagian pembuka", "footer": "Kaki halaman"}

var httpsLink = regexp.MustCompile(`^https://[^\s"'<>\\]+$`)

func issueMessage(is *Issue, where string) string {
	if is.Code == "too_big" {
		return "Ada isian yang terlalu panjang atau terlalu banyak" + where + "."
	}
	if strings.HasPrefix(is.Message, "Invalid") || strings.HasPrefix(is.Message, "Too") {
		return "Ada isian yang tidak valid" + where + "."
	}
	return ""
}

func filterItems(sec map[string]any, key string, keep func(map[string]any) bool, mapFn func(map[string]any) map[string]any) {
	out := []any{}
	for _, it := range listOf(sec[key]) {
		m := mapOf(it)
		if keep(m) {
			if mapFn != nil {
				m = mapFn(m)
			}
			out = append(out, m)
		}
	}
	sec[key] = out
}

func nonEmpty(list []any) []any {
	out := []any{}
	for _, x := range list {
		if strOf(x) != "" {
			out = append(out, x)
		}
	}
	return out
}

// ValidateLanding: isi dari editor Super Admin. Gambar harus diunggah lewat aplikasi kecuali yang sudah tersimpan.
func ValidateLanding(raw any, current map[string]any) (map[string]any, string) {
	v, is := LandingSchema.parse(raw, nil)
	if is != nil {
		top := ""
		if len(is.Path) > 0 {
			top = anyString(is.Path[0])
		}
		where := landingPartLabel[top]
		if where == "" {
			where = content.SectionLabel[top]
		}
		if where == "" {
			where = top
		}
		if m := issueMessage(is, " di bagian "+where); m != "" {
			return nil, m
		}
		return nil, is.Message
	}
	c := v.(map[string]any)
	known := map[string]bool{}
	for _, u := range LandingImages(current) {
		known[u] = true
	}
	for _, u := range LandingImages(c) {
		if !known[u] && !IsAllowedImageURL(u, "") {
			return nil, "Gambar harus diunggah lewat aplikasi."
		}
	}
	ct := mapOf(c["contact"])
	for _, l := range []struct{ label, key string }{{"Google Maps", "mapsUrl"}, {"Instagram", "instagram"}, {"Facebook", "facebook"}, {"TikTok", "tiktok"}, {"YouTube", "youtube"}} {
		if u := strOf(ct[l.key]); u != "" && !httpsLink.MatchString(u) {
			return nil, "Tautan " + l.label + " harus diawali https://"
		}
	}
	wa := NormalizeWhatsapp(strOf(ct["whatsapp"]))
	if wa != "" && (len(wa) < 9 || len(wa) > 15) {
		return nil, "Nomor WhatsApp tidak valid."
	}
	c["order"] = NormalizeOrder(c["order"])
	ct["whatsapp"] = wa
	filterItems(mapOf(c["businessTypes"]), "items", func(m map[string]any) bool { return strOf(m["name"]) != "" }, func(m map[string]any) map[string]any {
		m["points"] = nonEmpty(listOf(m["points"]))
		return m
	})
	filterItems(mapOf(c["features"]), "items", func(m map[string]any) bool { return strOf(m["title"]) != "" }, nil)
	filterItems(mapOf(c["showcase"]), "items", func(m map[string]any) bool { return strOf(m["image"]) != "" }, nil)
	filterItems(mapOf(c["steps"]), "items", func(m map[string]any) bool { return strOf(m["title"]) != "" }, nil)
	filterItems(mapOf(c["stats"]), "items", func(m map[string]any) bool { return strOf(m["value"]) != "" || strOf(m["label"]) != "" }, nil)
	filterItems(mapOf(c["about"]), "points", func(m map[string]any) bool { return strOf(m["title"]) != "" }, nil)
	pr := mapOf(c["pricing"])
	pr["freeFeatures"], pr["proFeatures"] = nonEmpty(listOf(pr["freeFeatures"])), nonEmpty(listOf(pr["proFeatures"]))
	filterItems(mapOf(c["testimonials"]), "items", func(m map[string]any) bool { return strOf(m["quote"]) != "" && strOf(m["name"]) != "" }, nil)
	filterItems(mapOf(c["faq"]), "items", func(m map[string]any) bool { return strOf(m["q"]) != "" && strOf(m["a"]) != "" }, nil)
	filterItems(mapOf(c["hero"]), "receiptLines", func(m map[string]any) bool { return strOf(m["label"]) != "" }, nil)
	return c, ""
}

// SetLanding: nil = kembali ke isi bawaan. Urutan kunci disimpan seperti skema (sama dengan JSON.stringify di Next.js).
func (s *Store) SetLanding(c map[string]any) error {
	if c == nil {
		_, err := s.DB.Exec(`DELETE FROM platform_settings WHERE key = 'landing'`)
		s.forgetGlobals()
		return err
	}
	return s.SetSetting("landing", OrderedJSON(LandingSchema, c))
}

// OrderedJSON: JSON dengan urutan kunci objek mengikuti skema.
func OrderedJSON(sc Schema, v any) string {
	var b strings.Builder
	writeOrdered(&b, sc, v)
	return b.String()
}

func writeOrdered(b *strings.Builder, sc Schema, v any) {
	switch t := sc.(type) {
	case SObj:
		m := mapOf(v)
		b.WriteByte('{')
		first := true
		for _, fld := range t {
			x, has := m[fld.Key]
			if !has {
				continue
			}
			if !first {
				b.WriteByte(',')
			}
			first = false
			b.WriteString(JSONStringify(fld.Key))
			b.WriteByte(':')
			writeOrdered(b, fld.S, x)
		}
		b.WriteByte('}')
	case SArr:
		b.WriteByte('[')
		switch arr := v.(type) {
		case []any:
			for i, x := range arr {
				if i > 0 {
					b.WriteByte(',')
				}
				writeOrdered(b, t.Item, x)
			}
		case []string:
			for i, x := range arr {
				if i > 0 {
					b.WriteByte(',')
				}
				b.WriteString(JSONStringify(x))
			}
		}
		b.WriteByte(']')
	default:
		b.WriteString(JSONStringify(v))
	}
}

// ---------- Panduan ----------

// ValidateGuide: isi editor panduan.
func ValidateGuide(raw any, current content.Guide) (content.Guide, string) {
	v, is := GuideSchema.parse(raw, nil)
	if is != nil {
		where := ""
		if len(is.Path) > 1 && is.Path[0] == "articles" {
			if i, ok := is.Path[1].(int); ok {
				where = " (artikel #" + itoa(i+1) + ")"
			}
		}
		if m := issueMessage(is, where); m != "" {
			return content.Guide{}, m
		}
		return content.Guide{}, is.Message + where
	}
	var g content.Guide
	b, _ := json.Marshal(v)
	_ = json.Unmarshal(b, &g)
	seen := map[string]bool{}
	for i, a := range g.Articles {
		if seen[a.Slug] {
			return content.Guide{}, "Alamat artikel \"" + a.Slug + "\" dipakai lebih dari sekali (artikel #" + itoa(i+1) + ")."
		}
		seen[a.Slug] = true
	}
	known := map[string]bool{}
	for _, a := range current.Articles {
		if a.Image != "" {
			known[a.Image] = true
		}
	}
	for _, a := range g.Articles {
		if a.Image != "" && !known[a.Image] && !IsAllowedImageURL(a.Image, "") {
			return content.Guide{}, "Gambar harus diunggah lewat aplikasi."
		}
	}
	return g, ""
}

func (s *Store) SetGuide(g *content.Guide) error {
	if g == nil {
		_, err := s.DB.Exec(`DELETE FROM platform_settings WHERE key = 'guide'`)
		s.forgetGlobals()
		return err
	}
	seen := []string{}
	for _, a := range content.DefaultGuide.Articles {
		seen = append(seen, a.Slug)
	}
	c := *g
	c.SeenDefaults = seen
	return s.SetSetting("guide", JSONStringify(c))
}
