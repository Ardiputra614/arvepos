package core

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Validasi field form dengan aturan dan pesan yang sama persis dengan skema zod (v4) di versi Next.
// Next membaca form dengan Object.fromEntries(fd) (field tidak ada = undefined) atau fd.get(k)
// (field tidak ada = null); keduanya menghasilkan pesan berbeda, jadi dipilih lewat missingNull.
// Galat yang dikembalikan adalah issues[0] zod: field pertama (urutan skema) yang gagal.

type zField struct {
	key   string
	check func(v string, has bool, missing string) string
}

func zodForm(f Form, missingNull bool, fields ...zField) string {
	missing := "undefined"
	if missingNull {
		missing = "null"
	}
	for _, z := range fields {
		v, has := f[z.key]
		if msg := z.check(v, has, missing); msg != "" {
			return indoMessage(z.key, msg)
		}
	}
	return ""
}

// zodCheck: BusinessError dari validasi zod, atau nil.
func zodCheck(f Form, missingNull bool, fields ...zField) error {
	if msg := zodForm(f, missingNull, fields...); msg != "" {
		return BusinessError(msg)
	}
	return nil
}

type zStrOpt struct {
	min      int
	minMsg   string
	max      int
	maxMsg   string
	optional bool // .optional() atau .default(...)
	noTrim   bool
}

func zStr(key string, o zStrOpt) zField {
	return zField{key, func(v string, has bool, missing string) string {
		if !has {
			if o.optional {
				return ""
			}
			if o.minMsg != "" {
				return o.minMsg // pesan "wajib diisi" juga dipakai bila field tidak dikirim
			}
			return "Invalid input: expected string, received " + missing
		}
		if !o.noTrim {
			v = strings.TrimSpace(v)
		}
		n := utf8.RuneCountInString(v) // zod v4 menghitung per code point
		if o.min > 0 && n < o.min {
			if o.minMsg != "" {
				return o.minMsg
			}
			return "Too small: expected string to have >=" + itoaCore(o.min) + " characters"
		}
		if o.max > 0 && n > o.max {
			if o.maxMsg != "" {
				return o.maxMsg
			}
			return "Too big: expected string to have <=" + itoaCore(o.max) + " characters"
		}
		return ""
	}}
}

type zNumOpt struct {
	isInt          bool
	min, max       float64
	minMsg, maxMsg string
	hasDefault     bool               // .default(x): field tidak ada = lolos
	nanMsg, intMsg string             // pesan khusus untuk isian kosong/bukan angka dan bukan bilangan bulat
	emptyIsMissing bool               // isian kosong ("") ditolak, tidak dianggap 0 seperti z.coerce
	refine         func(float64) bool // .refine(...) menggantikan min/max
	refineMsg      string
}

// zNum: z.coerce.number() dengan .int(), .min(), .max() (urutan pemeriksaan sama dengan rantai zod).
func zNum(key string, o zNumOpt) zField {
	return zField{key, func(v string, has bool, missing string) string {
		if !has && o.hasDefault {
			return ""
		}
		n := math.NaN()
		if has && !(o.emptyIsMissing && strings.TrimSpace(v) == "") {
			n = JSNumberString(v)
		}
		if math.IsNaN(n) || (!has && o.nanMsg != "") {
			if o.nanMsg != "" {
				return o.nanMsg
			}
			return "Invalid input: expected number, received NaN"
		}
		if math.IsInf(n, 0) {
			if n < 0 {
				return "Invalid input: expected number, received -Infinity"
			}
			return "Invalid input: expected number, received Infinity"
		}
		if o.refine != nil {
			if !o.refine(n) {
				return o.refineMsg
			}
			return ""
		}
		if o.isInt && n != math.Trunc(n) {
			if o.intMsg != "" {
				return o.intMsg
			}
			return "Invalid input: expected int, received number"
		}
		if n < o.min {
			if o.minMsg != "" {
				return o.minMsg
			}
			return "Too small: expected number to be >=" + JSNum(o.min)
		}
		if n > o.max {
			if o.maxMsg != "" {
				return o.maxMsg
			}
			return "Too big: expected number to be <=" + JSNum(o.max)
		}
		return ""
	}}
}

// zEnum: z.enum([...]) (hasDefault untuk .default(...)).
func zEnum(key string, hasDefault bool, opts ...string) zField {
	return zField{key, func(v string, has bool, missing string) string {
		if !has && hasDefault {
			return ""
		}
		if has {
			for _, o := range opts {
				if v == o {
					return ""
				}
			}
		}
		return "Invalid option: expected one of \"" + strings.Join(opts, "\"|\"") + "\""
	}}
}

// zEmail: z.string().trim()[.toLowerCase()].email(msg); emptyOK untuk z.union([z.literal(""), ...]).optional().
func zEmail(key, msg string, emptyOK, lower bool) zField {
	prep := func(v string) string {
		v = strings.TrimSpace(v)
		if lower {
			v = strings.ToLower(v)
		}
		return v
	}
	if msg == "" {
		msg = "Invalid email address"
	}
	return zField{key, func(v string, has bool, missing string) string {
		if !has {
			if emptyOK {
				return ""
			}
			return "Invalid input: expected string, received " + missing
		}
		if emptyOK && v == "" {
			return ""
		}
		if !zodEmail.MatchString(prep(v)) {
			return msg
		}
		return ""
	}}
}

// zAny: z.string() tanpa batas (hanya wajib ada).
func zAny(key string) zField { return zStr(key, zStrOpt{noTrim: true}) }

func itoaCore(n int) string { return JSNum(float64(n)) }

// zQuantity: quantity(min) di app/actions/materials.ts.
func zQuantity(key string, min float64, hasDefault bool) zField {
	return zNum(key, zNumOpt{hasDefault: hasDefault, refine: func(n float64) bool { return n >= min && n <= 1_000_000 }, refineMsg: "Jumlah tidak valid"})
}

// Nama isian untuk pesan galat bawaan (pesan khusus seperti "SKU wajib diisi" tetap dipakai apa adanya).
var zFieldLabel = map[string]string{
	"actual": "Stok fisik", "address": "Alamat", "amount": "Jumlah biaya", "barcode": "Barcode", "businessType": "Jenis usaha", "category": "Kategori",
	"cost": "Harga modal", "customerType": "Jenis pelanggan", "description": "Deskripsi", "email": "Email", "items": "Daftar pilihan",
	"materialId": "Bahan", "maxSelect": "Maksimal pilihan", "memberPrice": "Harga member", "minStock": "Stok minimum", "name": "Nama",
	"note": "Catatan", "password": "Password", "phone": "Nomor HP", "price": "Harga", "productId": "Produk", "productType": "Jenis produk",
	"purchaseCost": "Modal", "qty": "Jumlah", "qtyPerUnit": "Kebutuhan per produk", "reason": "Alasan", "receiptFooter": "Teks bawah struk",
	"role": "Peran", "sku": "SKU", "stock": "Stok", "supplier": "Supplier", "supplierId": "Supplier", "taxRate": "Pajak", "type": "Jenis",
	"unit": "Satuan", "unitCost": "Harga satuan", "wholesalePrice": "Harga grosir",
}

var (
	reStrMin = regexp.MustCompile(`^Too small: expected string to have >=(\d+) characters$`)
	reStrMax = regexp.MustCompile(`^Too big: expected string to have <=(\d+) characters$`)
	reNumMin = regexp.MustCompile(`^Too small: expected number to be >=(-?[\d.]+)$`)
	reNumMax = regexp.MustCompile(`^Too big: expected number to be <=(-?[\d.]+)$`)
)

// indoMessage: pesan galat zod (bahasa Inggris) menjadi kalimat bahasa Indonesia dengan nama isiannya.
func indoMessage(key, msg string) string {
	label := zFieldLabel[key]
	if label == "" {
		label = "Isian"
	}
	num := func(s string) string {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.Abs(f) < 1000 {
			return s
		}
		return strings.TrimLeft(FormatRupiah(f), "Rp \u00a0")
	}
	switch {
	case reStrMin.MatchString(msg):
		if n := reStrMin.FindStringSubmatch(msg)[1]; n == "1" {
			return label + " wajib diisi"
		} else {
			return label + " minimal " + n + " karakter"
		}
	case reStrMax.MatchString(msg):
		return label + " maksimal " + reStrMax.FindStringSubmatch(msg)[1] + " karakter"
	case reNumMin.MatchString(msg):
		if v := reNumMin.FindStringSubmatch(msg)[1]; v == "0" {
			return label + " tidak boleh negatif"
		} else {
			return label + " minimal " + num(v)
		}
	case reNumMax.MatchString(msg):
		return label + " maksimal " + num(reNumMax.FindStringSubmatch(msg)[1])
	case strings.HasPrefix(msg, "Invalid input: expected number"):
		return label + " harus berupa angka"
	case msg == "Invalid input: expected int, received number":
		return label + " harus bilangan bulat (tanpa koma)"
	case strings.HasPrefix(msg, "Invalid input: expected string"):
		return label + " wajib diisi"
	case strings.HasPrefix(msg, "Invalid option"):
		return label + " tidak valid"
	case msg == "Invalid email address":
		return "Email tidak valid"
	}
	return msg
}
