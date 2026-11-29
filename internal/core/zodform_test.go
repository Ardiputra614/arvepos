package core

import (
	"strings"
	"testing"
)

// Perilaku yang dicocokkan langsung dengan zod (node) milik versi Next.
func TestZodFormMatchesZod(t *testing.T) {
	cases := []struct {
		name string
		f    Form
		z    zField
		want string
	}{
		{"enum hilang", Form{}, zEnum("t", false, "A", "B"), `Invalid option: expected one of "A"|"B"`},
		{"enum default hilang", Form{}, zEnum("t", true, "A", "B"), ""},
		{"email union salah", Form{"e": "x@"}, zEmail("e", "", true, false), "Invalid email address"},
		{"coerce Infinity", Form{"n": "Infinity"}, zNum("n", zNumOpt{min: -1e18, max: 1e18}), "Invalid input: expected number, received Infinity"},
		{"coerce kosong", Form{"n": ""}, zNum("n", zNumOpt{isInt: true, min: 1, max: 9}), "Too small: expected number to be >=1"},
		{"coerce -Infinity", Form{"n": "-Infinity"}, zNum("n", zNumOpt{min: -1e18, max: 1e18}), "Invalid input: expected number, received -Infinity"},
		{"int", Form{"n": "1.5"}, zNum("n", zNumOpt{isInt: true, min: 0, max: 9}), "Invalid input: expected int, received number"},
		{"refine NaN", Form{"n": "abc"}, zNum("n", zNumOpt{refine: func(n float64) bool { return n > 0 }, refineMsg: "X"}), "Invalid input: expected number, received NaN"},
		{"min+max str", Form{"s": "  "}, zStr("s", zStrOpt{min: 1, max: 3}), "Too small: expected string to have >=1 characters"},
		{"default undefined coerce", Form{}, zNum("a", zNumOpt{hasDefault: true, max: 1}), ""},
		{"emoji len", Form{"s": "😀😀"}, zStr("s", zStrOpt{max: 2, noTrim: true}), ""},
		{"emoji len lebih", Form{"s": "😀😀😀"}, zStr("s", zStrOpt{max: 2, noTrim: true}), "Too big: expected string to have <=2 characters"},
		{"toLowerCase email", Form{"e": "A@B.CO"}, zEmail("e", "E", false, true), ""},
	}
	for _, c := range cases {
		v, has := c.f[c.z.key]
		if got := c.z.check(v, has, "undefined"); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestIndoMessages(t *testing.T) {
	cases := []struct {
		f    Form
		z    zField
		want string
	}{
		{Form{"unit": "  "}, zStr("unit", zStrOpt{min: 1, max: 20}), "Satuan wajib diisi"},
		{Form{"name": "a"}, zStr("name", zStrOpt{min: 2, max: 80}), "Nama minimal 2 karakter"},
		{Form{"phone": strings.Repeat("1", 31)}, zStr("phone", zStrOpt{max: 30, optional: true}), "Nomor HP maksimal 30 karakter"},
		{Form{"qty": "x"}, zNum("qty", zNumOpt{min: 0, max: 9}), "Jumlah harus berupa angka"},
		{Form{"actual": "-1"}, zNum("actual", zNumOpt{min: 0, max: 1_000_000}), "Stok fisik tidak boleh negatif"},
		{Form{"actual": "2000000"}, zNum("actual", zNumOpt{min: 0, max: 1_000_000}), "Stok fisik maksimal 1.000.000"},
		{Form{"customerType": "X"}, zEnum("customerType", true, "GENERAL"), "Jenis pelanggan tidak valid"},
		{Form{}, zStr("name", zStrOpt{min: 1, minMsg: "Nama supplier wajib diisi"}), "Nama supplier wajib diisi"},
	}
	for _, c := range cases {
		if got := zodForm(c.f, false, c.z); got != c.want {
			t.Errorf("%v: got %q want %q", c.f, got, c.want)
		}
	}
}
