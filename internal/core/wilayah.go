package core

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
)

// Wilayah Indonesia untuk alamat toko: provinsi → kabupaten/kota → kecamatan.
// Sumber dan lisensi data: WILAYAH-NOTICE.txt (idn-area-data, ODbL).

//go:embed wilayah.json
var wilayahRaw []byte

type Region struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type wilayahData struct {
	Provinces [][2]string            `json:"provinces"`
	Regencies map[string][][2]string `json:"regencies"`
	Districts map[string][][2]string `json:"districts"`
	names     map[string]string
}

var (
	wilayahOnce sync.Once
	wilayah     wilayahData
)

func loadWilayah() *wilayahData {
	wilayahOnce.Do(func() {
		_ = json.Unmarshal(wilayahRaw, &wilayah)
		wilayah.names = map[string]string{}
		add := func(rows [][2]string) {
			for _, r := range rows {
				wilayah.names[r[0]] = r[1]
			}
		}
		add(wilayah.Provinces)
		for _, v := range wilayah.Regencies {
			add(v)
		}
		for _, v := range wilayah.Districts {
			add(v)
		}
	})
	return &wilayah
}

func toRegions(rows [][2]string) []Region {
	out := make([]Region, 0, len(rows))
	for _, r := range rows {
		out = append(out, Region{Code: r[0], Name: r[1]})
	}
	return out
}

// Regions: provinsi (parent kosong), kabupaten/kota (parent = kode provinsi), atau kecamatan (parent = kode kab/kota).
func Regions(parent string) []Region {
	w := loadWilayah()
	switch strings.Count(parent, ".") {
	case 0:
		if parent == "" {
			return toRegions(w.Provinces)
		}
		return toRegions(w.Regencies[parent])
	case 1:
		return toRegions(w.Districts[parent])
	}
	return []Region{}
}

// RegionName: nama wilayah dari kodenya ("" bila tidak dikenal).
func RegionName(code string) string { return loadWilayah().names[code] }

// ValidateRegion: kecamatan harus di kabupaten/kota itu, dan kabupaten/kota di provinsi itu.
func ValidateRegion(province, regency, district string) error {
	switch {
	case province == "" || RegionName(province) == "" || strings.Contains(province, "."):
		return BusinessError("Pilih provinsi")
	case regency == "" || !strings.HasPrefix(regency, province+".") || strings.Count(regency, ".") != 1 || RegionName(regency) == "":
		return BusinessError("Pilih kabupaten/kota")
	case district == "" || !strings.HasPrefix(district, regency+".") || strings.Count(district, ".") != 2 || RegionName(district) == "":
		return BusinessError("Pilih kecamatan")
	}
	return nil
}

var phoneJunk = regexp.MustCompile(`[\s\-().]`)
var phoneOK = regexp.MustCompile(`^(\+62|62|0)[1-9][0-9]{7,12}$`)

// NormalizeStorePhone: nomor HP/telepon Indonesia (08…, 62…, +62…), spasi dan tanda hubung dibuang.
func NormalizeStorePhone(raw string) (string, error) {
	p := phoneJunk.ReplaceAllString(strings.TrimSpace(raw), "")
	if p == "" {
		return "", BusinessError("Nomor HP toko wajib diisi")
	}
	if !phoneOK.MatchString(p) {
		return "", BusinessError("Nomor HP tidak valid, contoh 081234567890")
	}
	return p, nil
}

// StoreLocation: alamat toko lengkap (wajib saat daftar).
type StoreLocation struct {
	Address, Phone, Province, Regency, District string
}

// Validate: memeriksa dan merapikan isian alamat toko.
func (l *StoreLocation) Validate() error {
	l.Address = strings.TrimSpace(l.Address)
	if JSLen(l.Address) < 5 {
		return BusinessError("Alamat toko wajib diisi (nama jalan, nomor, RT/RW)")
	}
	if JSLen(l.Address) > 200 {
		return BusinessError("Alamat toko maksimal 200 karakter")
	}
	phone, err := NormalizeStorePhone(l.Phone)
	if err != nil {
		return err
	}
	l.Phone = phone
	l.Province, l.Regency, l.District = strings.TrimSpace(l.Province), strings.TrimSpace(l.Regency), strings.TrimSpace(l.District)
	return ValidateRegion(l.Province, l.Regency, l.District)
}

// RegionText: "Kec. X, Kota Y, Provinsi" untuk tampilan.
func RegionText(district, regency, province string) string {
	parts := []string{}
	if n := RegionName(district); n != "" {
		parts = append(parts, "Kec. "+n)
	}
	if n := RegionName(regency); n != "" {
		parts = append(parts, strings.Replace(n, "Kabupaten ", "Kab. ", 1))
	}
	if n := RegionName(province); n != "" {
		parts = append(parts, n)
	}
	return strings.Join(parts, ", ")
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
