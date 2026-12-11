package core

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"posgo/internal/content"
)

func sectionKeys() []string { return content.SectionKeys }

// Pemeriksa skema kecil yang meniru perilaku zod v4 yang dipakai versi Next.js (lib/landing-content.ts,
// lib/guide-content.ts): string di-trim, kunci tak dikenal dibuang, dan hanya isu pertama yang dilaporkan.

type Issue struct {
	Code    string // invalid_type, too_big, too_small, invalid_value, invalid_format, invalid_union
	Message string
	Path    []any
}

type Schema interface {
	parse(v any, path []any) (any, *Issue)
}

func Parse(s Schema, v any) (any, *Issue) { return s.parse(v, nil) }

// ParseJSON: json → nilai Go (angka float64) → skema.
func ParseJSON(s Schema, raw []byte) (any, *Issue, bool) {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil, nil, false
	}
	out, is := s.parse(v, nil)
	return out, is, true
}

func with(path []any, k any) []any {
	p := make([]any, len(path), len(path)+1)
	copy(p, path)
	return append(p, k)
}

func typeName(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case float64:
		return "number"
	case bool:
		return "boolean"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "unknown"
}

func invalidType(expected string, v any, path []any, missing bool) *Issue {
	got := typeName(v)
	if missing {
		got = "undefined"
	}
	return &Issue{"invalid_type", "Invalid input: expected " + expected + ", received " + got, path}
}

type SStr struct {
	Min      int
	MinMsg   string
	Max      int // 0 = tanpa batas
	Regex    *regexp.Regexp
	RegexMsg string
	Email    bool
	EmailMsg string
	NoTrim   bool
}

var zodEmail = regexp.MustCompile(`^(?:[A-Za-z0-9_'+\-]+\.)*[A-Za-z0-9_'+\-]*[A-Za-z0-9_+-]@(?:[A-Za-z0-9][A-Za-z0-9\-]*\.)+[A-Za-z]{2,}$`)

func Text(max int) SStr { return SStr{Max: max} }

func (s SStr) parse(v any, path []any) (any, *Issue) {
	str, ok := v.(string)
	if !ok {
		return nil, invalidType("string", v, path, false)
	}
	if !s.NoTrim {
		str = strings.TrimSpace(str)
	}
	n := utf8.RuneCountInString(str) // zod v4 menghitung per code point
	if s.Min > 0 && n < s.Min {
		msg := s.MinMsg
		if msg == "" {
			msg = "Too small: expected string to have >=" + itoa(s.Min) + " characters"
		}
		return nil, &Issue{"too_small", msg, path}
	}
	// .email() dideklarasikan sebelum .max() di skema kontak, jadi diperiksa lebih dulu.
	if s.Email && !zodEmail.MatchString(str) {
		msg := s.EmailMsg
		if msg == "" {
			msg = "Invalid email address"
		}
		return nil, &Issue{"invalid_format", msg, path}
	}
	if s.Max > 0 && n > s.Max {
		return nil, &Issue{"too_big", "Too big: expected string to have <=" + itoa(s.Max) + " characters", path}
	}
	if s.Regex != nil && !s.Regex.MatchString(str) {
		msg := s.RegexMsg
		if msg == "" {
			msg = "Invalid string: must match pattern"
		}
		return nil, &Issue{"invalid_format", msg, path}
	}
	return str, nil
}

type SBool struct{}

func (SBool) parse(v any, path []any) (any, *Issue) {
	b, ok := v.(bool)
	if !ok {
		return nil, invalidType("boolean", v, path, false)
	}
	return b, nil
}

type SEnum []string

func (e SEnum) parse(v any, path []any) (any, *Issue) {
	s, ok := v.(string)
	if !ok || !contains(e, s) {
		return nil, &Issue{"invalid_value", "Invalid option: expected one of \"" + strings.Join(e, "\"|\"") + "\"", path}
	}
	return s, nil
}

// SEmptyOr: z.union([z.literal(""), inner]).
type SEmptyOr struct{ Inner Schema }

func (u SEmptyOr) parse(v any, path []any) (any, *Issue) {
	if s, ok := v.(string); ok {
		if s == "" {
			return "", nil
		}
		return u.Inner.parse(v, path)
	}
	return nil, &Issue{"invalid_union", "Invalid input", path}
}

type SArr struct {
	Item Schema
	Max  int
}

func (a SArr) parse(v any, path []any) (any, *Issue) {
	arr, ok := v.([]any)
	if !ok {
		return nil, invalidType("array", v, path, false)
	}
	if a.Max >= 0 && len(arr) > a.Max {
		return nil, &Issue{"too_big", "Too big: expected array to have <=" + itoa(a.Max) + " items", path}
	}
	out := make([]any, 0, len(arr))
	for i, x := range arr {
		y, is := a.Item.parse(x, with(path, i))
		if is != nil {
			return nil, is
		}
		out = append(out, y)
	}
	return out, nil
}

type Field struct {
	Key      string
	S        Schema
	Optional bool
}

type SObj []Field

func (o SObj) parse(v any, path []any) (any, *Issue) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, invalidType("object", v, path, false)
	}
	out := map[string]any{}
	for _, f := range o {
		x, has := m[f.Key]
		if !has {
			if f.Optional {
				continue
			}
			if _, isStr := f.S.(SStr); isStr {
				return nil, invalidType("string", nil, with(path, f.Key), true)
			}
			return nil, &Issue{"invalid_type", "Invalid input: expected " + expectedOf(f.S) + ", received undefined", with(path, f.Key)}
		}
		y, is := f.S.parse(x, with(path, f.Key))
		if is != nil {
			return nil, is
		}
		out[f.Key] = y
	}
	return out, nil
}

// Shape: skema satu kunci (untuk membaca bagian halaman utama satu per satu).
func (o SObj) Shape(key string) Schema {
	for _, f := range o {
		if f.Key == key {
			return f.S
		}
	}
	return nil
}

func expectedOf(s Schema) string {
	switch s.(type) {
	case SStr:
		return "string"
	case SBool:
		return "boolean"
	case SArr:
		return "array"
	case SObj:
		return "object"
	case SEnum:
		return "string"
	}
	return "unknown"
}

// ---------- Skema halaman utama ----------

var img = Text(500)

func items(max int, fields ...Field) SArr { return SArr{SObj(fields), max} }
func f(k string, s Schema) Field          { return Field{Key: k, S: s} }

var LandingSchema = SObj{
	f("enabled", SBool{}),
	f("theme", SEnum{"segar", "malam"}),
	f("accent", SEmptyOr{SStr{Regex: regexp.MustCompile(`^#[0-9a-fA-F]{6}$`), RegexMsg: "Warna harus format #RRGGBB.", NoTrim: true}}),
	f("order", SArr{SEnum(sectionKeys()), 11}),
	f("seo", SObj{f("title", Text(70)), f("description", Text(160)), f("image", img)}),
	f("nav", SObj{f("loginLabel", Text(20)), f("ctaLabel", Text(24))}),
	f("hero", SObj{f("title", SStr{Min: 3, MinMsg: "Judul utama wajib diisi.", Max: 90}), f("subtitle", Text(240)), f("primaryLabel", Text(30)),
		f("secondaryLabel", Text(30)), f("image", img), f("receiptTitle", Text(30)), f("receiptLines", items(8, f("label", Text(40)), f("value", Text(16)))),
		f("receiptTotalLabel", Text(24)), f("receiptTotalValue", Text(20))}),
	f("stats", SObj{f("show", SBool{}), f("items", items(6, f("value", Text(16)), f("label", Text(50))))}),
	f("businessTypes", SObj{f("show", SBool{}), f("title", Text(80)), f("subtitle", Text(240)),
		f("items", items(10, f("name", Text(30)), f("description", Text(240)), f("image", img), f("points", SArr{Text(80), 6})))}),
	f("features", SObj{f("show", SBool{}), f("title", Text(80)), f("subtitle", Text(240)), f("items", items(15, f("title", Text(50)), f("description", Text(200))))}),
	f("showcase", SObj{f("show", SBool{}), f("title", Text(80)), f("subtitle", Text(240)), f("items", items(8, f("image", img), f("caption", Text(80))))}),
	f("steps", SObj{f("show", SBool{}), f("title", Text(80)), f("items", items(6, f("title", Text(50)), f("description", Text(200))))}),
	f("about", SObj{f("show", SBool{}), f("title", Text(80)), f("body", Text(2000)), f("image", img), f("points", items(4, f("title", Text(40)), f("description", Text(240))))}),
	f("pricing", SObj{f("show", SBool{}), f("title", Text(80)), f("subtitle", Text(240)), f("freeName", Text(24)), f("freeFeatures", SArr{Text(80), 8}),
		f("proName", Text(24)), f("proFeatures", SArr{Text(80), 10}), f("proPriceFallback", Text(40)), f("note", Text(240))}),
	f("testimonials", SObj{f("show", SBool{}), f("title", Text(80)), f("items", items(9, f("quote", Text(400)), f("name", Text(50)), f("role", Text(60)), f("photo", img)))}),
	f("faq", SObj{f("show", SBool{}), f("title", Text(80)), f("items", items(15, f("q", Text(140)), f("a", Text(800))))}),
	f("contact", SObj{f("show", SBool{}), f("title", Text(80)), f("subtitle", Text(240)), f("whatsapp", Text(20)),
		f("email", SEmptyOr{SStr{Email: true, EmailMsg: "Format email kontak tidak valid.", Max: 100}}), f("phone", Text(24)), f("address", Text(240)),
		f("hours", Text(80)), f("mapsUrl", Text(300)), f("instagram", Text(300)), f("facebook", Text(300)), f("tiktok", Text(300)), f("youtube", Text(300))}),
	f("cta", SObj{f("show", SBool{}), f("title", Text(90)), f("subtitle", Text(240)), f("label", Text(30))}),
	f("footer", SObj{f("text", Text(240))}),
}

// ---------- Skema panduan ----------

var GuideRoles = []string{"OWNER", "ADMIN", "MANAGER", "CASHIER", "WAREHOUSE", "SUPERADMIN"}
var GuideTypes = BusinessTypes // sama dengan jenis usaha; APOTEK sebelumnya tidak ada dan membuat panduan gagal disimpan

var GuideSchema = SObj{
	f("title", SStr{Min: 2, Max: 80}),
	f("intro", Text(400)),
	f("articles", SArr{SObj{
		f("slug", SStr{Min: 2, MinMsg: "Alamat artikel minimal 2 karakter.", Max: 60, Regex: regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`), RegexMsg: "Alamat artikel hanya huruf kecil, angka, dan tanda hubung."}),
		f("category", SStr{Max: 40, Min: 1, MinMsg: "Kategori artikel wajib diisi."}),
		f("title", SStr{Max: 90, Min: 3, MinMsg: "Judul artikel wajib diisi."}),
		f("summary", Text(200)),
		f("body", Text(12000)),
		f("image", Text(500)),
		f("roles", SArr{SEnum(GuideRoles), len(GuideRoles)}),
		f("businessTypes", SArr{SEnum(GuideTypes), len(GuideTypes)}),
	}, 120}),
	{Key: "seenDefaults", S: SArr{SStr{Max: 60, NoTrim: true}, 400}, Optional: true},
}

// TicketInputSchema: sama dengan ticketInputSchema di lib/queue.ts (pesan galat bawaan zod).
var TicketInputSchema = SObj{
	{Key: "customerName", S: Text(60), Optional: true},
	{Key: "phone", S: Text(20), Optional: true},
	{Key: "note", S: Text(200), Optional: true},
	{Key: "vehiclePlate", S: Text(15), Optional: true},
	{Key: "staff", S: Text(40), Optional: true},
	{Key: "service", S: Text(40), Optional: true},
	{Key: "kiosk", S: SBool{}, Optional: true},
}
