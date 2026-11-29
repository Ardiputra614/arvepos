package core

import (
	"math"
	"regexp"
	"strings"
)

// Padanan aksi Super Admin di app/actions/topup.ts: pengaturan, produk, sinkron katalog, isian nomor tujuan.

// zodNumIssue: pesan zod untuk z.coerce.number() dengan batas.
func ZodNumIssue(n float64, integer bool, min, max float64) string {
	if math.IsNaN(n) {
		return "Invalid input: expected number, received NaN"
	}
	if integer && (n != math.Trunc(n) || math.IsInf(n, 0)) {
		return "Invalid input: expected int, received number"
	}
	if n < min {
		return "Too small: expected number to be >=" + JSNum(min)
	}
	if n > max {
		return "Too big: expected number to be <=" + JSNum(max)
	}
	return ""
}

func (s *Store) SaveTopupSettings(f Form) (string, error) {
	cur := s.PlatformTopup()
	num := func(k string, fallback float64) float64 {
		v, ok := f.Get(k)
		if !ok || v == "" {
			return fallback
		}
		return JSNumberString(v)
	}
	type fld struct {
		key     string
		val     float64
		integer bool
		max     float64
	}
	fields := []fld{
		{"marginFlat", num("marginFlat", float64(cur.MarginFlat)), true, 1e8},
		{"minDeposit", num("minDeposit", float64(cur.MinDeposit)), true, 1e8},
		{"maxDeposit", num("maxDeposit", float64(cur.MaxDeposit)), true, 1e8},
		{"maxBalance", num("maxBalance", float64(cur.MaxBalance)), true, 1e8},
		{"withdrawMin", num("withdrawMin", float64(cur.WithdrawMin)), true, 1e8},
		{"withdrawFee", num("withdrawFee", float64(cur.WithdrawFee)), true, 1e8},
		{"withdrawFeePercent", num("withdrawFeePercent", cur.WithdrawFeePercent), false, 50},
		{"withdrawCooldownDays", num("withdrawCooldownDays", float64(cur.WithdrawCooldownDays)), true, 90},
		{"defaultMarkup", num("defaultMarkup", float64(cur.DefaultMarkup)), true, 1e8},
		{"vipMinBalance", num("vipMinBalance", float64(cur.VipMinBalance)), true, 1e8},
	}
	vals := map[string]float64{}
	for _, x := range fields {
		if m := ZodNumIssue(x.val, x.integer, 0, x.max); m != "" {
			return "", BusinessError("Isian tidak valid: " + m)
		}
		vals[x.key] = x.val
	}
	p := cur
	p.Enabled, p.VipBlockAllBelowMin = f.On("enabled"), f.On("vipBlockAllBelowMin")
	p.MarginFlat, p.MinDeposit, p.MaxDeposit, p.MaxBalance = int64(vals["marginFlat"]), int64(vals["minDeposit"]), int64(vals["maxDeposit"]), int64(vals["maxBalance"])
	p.WithdrawMin, p.WithdrawFee, p.WithdrawFeePercent = int64(vals["withdrawMin"]), int64(vals["withdrawFee"]), vals["withdrawFeePercent"]
	p.WithdrawCooldownDays, p.DefaultMarkup, p.VipMinBalance = int(vals["withdrawCooldownDays"]), int64(vals["defaultMarkup"]), int64(vals["vipMinBalance"])
	if p.MinDeposit > p.MaxDeposit {
		return "", BusinessError("Minimal isi saldo tidak boleh lebih dari maksimal.")
	}
	if err := s.SetPlatformTopup(p); err != nil {
		return "", err
	}
	// Batas saldo VIP berubah: status rendah/aman dihitung ulang dari saldo terakhir.
	if last := s.VipBalanceState().Balance; last != nil {
		v := float64(*last)
		s.CheckVipBalance(&v, Now())
	}
	return "Pengaturan topup disimpan.", nil
}

// FormAll: semua nilai satu kunci (fd.getAll).
type FormAll func(key string) []string

func (s *Store) SaveTopupProducts(f Form, all FormAll) (string, error) {
	cur := s.PlatformTopup()
	disabled := []string{}
	margins := map[string]int64{}
	over := map[string]SkuOverride{}
	for k, v := range cur.SkuOverrides {
		over[k] = v
	}
	services := all("service")
	for _, slug := range services {
		if f.Str("svc_on:"+slug) != "on" {
			disabled = append(disabled, slug)
		}
		if m, ok := f.Get("svc_margin:" + slug); ok && m != "" {
			n := JSRound(JSNumberString(m))
			if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
				return "", BusinessError("Untung layanan " + slug + " tidak valid.")
			}
			margins[slug] = int64(n)
		}
	}
	for _, sku := range all("sku") {
		enabled := f.Str("sku_on:"+sku) == "on"
		var cost *int64
		if c, ok := f.Get("sku_cost:" + sku); ok && c != "" {
			n := JSRound(JSNumberString(c))
			if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
				return "", BusinessError("Harga produk " + sku + " tidak valid.")
			}
			v := int64(n)
			cost = &v
		}
		if enabled && cost == nil {
			delete(over, sku)
			continue
		}
		o := SkuOverride{Cost: cost}
		if !enabled {
			off := false
			o.Enabled = &off
		}
		over[sku] = o
	}
	keep := []string{}
	for _, d := range cur.DisabledServices {
		if !contains(services, d) {
			keep = append(keep, d)
		}
	}
	mb := map[string]int64{}
	for k, v := range cur.MarginByService {
		if !contains(services, k) {
			mb[k] = v
		}
	}
	for k, v := range margins {
		mb[k] = v
	}
	p := cur
	p.DisabledServices, p.MarginByService, p.SkuOverrides = append(keep, disabled...), mb, over
	if err := s.SetPlatformTopup(p); err != nil {
		return "", err
	}
	return "Pengaturan produk disimpan.", nil
}

func (s *Store) RefreshCatalogNow() (string, error) {
	r, err := s.SyncTopupProducts()
	if err != nil {
		return "", BusinessError(err.Error())
	}
	parts := []string{}
	if r.Prepaid != nil {
		parts = append(parts, itoa(*r.Prepaid)+" produk prabayar")
	}
	if r.Game != nil {
		parts = append(parts, itoa(*r.Game)+" produk game")
	}
	joined := strings.Join(parts, ", ")
	if len(r.Errors) > 0 {
		if joined == "" {
			joined = "-"
		}
		return "", BusinessError("Sebagian gagal (" + strings.Join(r.Errors, "; ") + "). Tersimpan: " + joined + ".")
	}
	return "Katalog disinkronkan: " + joined + ".", nil
}

var slugRe = regexp.MustCompile(`^[a-z0-9-]{1,80}$`)

func (s *Store) SaveServiceInput(f Form) (string, error) {
	cur := s.PlatformTopup()
	slug := f.Str("slug")
	if !slugRe.MatchString(slug) {
		return "", BusinessError("Layanan tidak valid.")
	}
	inputs := map[string]ServiceInput{}
	for k, v := range cur.ServiceInputs {
		inputs[k] = v
	}
	if f.Str("reset") == "1" {
		delete(inputs, slug)
	} else {
		two := f.Str("format") == "two"
		f1, f2 := strings.TrimSpace(f.Str("field1")), strings.TrimSpace(f.Str("field2"))
		if f1 == "" {
			return "", BusinessError("Nama isian pertama wajib diisi.")
		}
		if two && f2 == "" {
			return "", BusinessError("Nama isian kedua wajib diisi.")
		}
		in := ServiceInput{Format: "one", Field1: f1, Field1Placeholder: strings.TrimSpace(f.Str("field1_placeholder"))}
		if two {
			p2 := strings.TrimSpace(f.Str("field2_placeholder"))
			in.Format, in.Field2, in.Field2Placeholder = "two", &f2, &p2
		}
		for _, x := range []struct {
			v   string
			max int
		}{{in.Field1, 40}, {in.Field1Placeholder, 60}, {f2, 40}, {strings.TrimSpace(f.Str("field2_placeholder")), 60}} {
			if JSLen(x.v) > x.max {
				return "", BusinessError("Isian tidak valid: Too big: expected string to have <=" + itoa(x.max) + " characters")
			}
		}
		inputs[slug] = in
	}
	p := cur
	p.ServiceInputs = inputs
	if err := s.SetPlatformTopup(p); err != nil {
		return "", err
	}
	return "Isian nomor tujuan disimpan.", nil
}
