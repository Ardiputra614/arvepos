package core

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Form: field form seperti dari browser (padanan FormData). Dipakai /api/v1/actions/<nama> untuk aplikasi HP
// dan web, supaya izin, validasi, dan batas paket sama di semua tempat.
type Form map[string]string

// FormFromJSON: nilai JSON menjadi field form: true → "on", false/null dilewati, objek/array → JSON.
func FormFromJSON(m map[string]json.RawMessage) Form {
	f := Form{}
	for k, raw := range m {
		t := bytes.TrimSpace(raw)
		if len(t) == 0 {
			continue
		}
		switch {
		case string(t) == "null" || string(t) == "false":
			continue
		case string(t) == "true":
			f[k] = "on"
		case t[0] == '"':
			var s string
			if json.Unmarshal(t, &s) == nil {
				f[k] = s
			}
		case t[0] == '{' || t[0] == '[':
			var b bytes.Buffer
			if json.Compact(&b, t) == nil {
				f[k] = b.String()
			}
		default:
			var n float64
			if json.Unmarshal(t, &n) == nil {
				f[k] = JSNum(n)
			}
		}
	}
	return f
}

func (f Form) Get(k string) (string, bool) { v, ok := f[k]; return v, ok }

// Str: nilai teks (kosong bila tidak ada), seperti String(fd.get(k) ?? "").
func (f Form) Str(k string) string { return f[k] }

// On: checkbox tercentang.
func (f Form) On(k string) bool { return f[k] == "on" }

var jsNumRe = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

// JSNumberString: Number(teks) di JavaScript (spasi diabaikan, kosong = 0, selain angka = NaN).
func JSNumberString(s string) float64 {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0
	}
	switch t {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(t) > 2 && t[0] == '0' {
		base := 0
		switch t[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base > 0 {
			if n, err := strconv.ParseUint(t[2:], base, 64); err == nil {
				return float64(n)
			}
			return math.NaN()
		}
	}
	if !jsNumRe.MatchString(t) {
		return math.NaN()
	}
	n, err := strconv.ParseFloat(t, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return n
		}
		return math.NaN()
	}
	return n
}

// num: z.coerce.number() dengan nilai bawaan bila field tidak ada. ok=false bila bukan angka atau di luar batas.
func (f Form) num(k string, def *float64, min, max float64, integer bool) (float64, bool) {
	v, has := f[k]
	if !has {
		if def != nil {
			return *def, true
		}
		return math.NaN(), false
	}
	n := JSNumberString(v)
	if math.IsNaN(n) || math.IsInf(n, 0) || n < min || n > max || (integer && n != math.Trunc(n)) {
		return n, false
	}
	return n, true
}

func ptrF(v float64) *float64 { return &v }

// text: z.string().trim().max(n) (opsional). ok=false bila terlalu panjang. present=false bila tidak dikirim.
func (f Form) text(k string, max int) (val string, present, ok bool) {
	v, has := f[k]
	if !has {
		return "", false, true
	}
	v = strings.TrimSpace(v)
	return v, true, JSLen(v) <= max
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
