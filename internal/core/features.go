package core

import "encoding/json"

// Padanan lib/features.ts: fitur yang tampil per jenis usaha.

type Features struct {
	Barcode    bool `json:"barcode"`
	PriceTiers bool `json:"priceTiers"`
	Variants   bool `json:"variants"`
	Options    bool `json:"options"`
	Materials  bool `json:"materials"`
	// CashierStock: kasir boleh mencatat barang masuk, koreksi, dan stock opname (bawaan mati).
	CashierStock bool `json:"cashierStock"`
}

var FeatureKeys = []string{"barcode", "priceTiers", "variants", "options", "materials", "cashierStock"}

var FeatureInfo = map[string][2]string{
	"barcode":      {"Barcode & scan", "Kolom barcode di produk dan tombol scan di kasir."},
	"priceTiers":   {"Harga member & grosir", "Harga berbeda untuk pelanggan member dan grosir."},
	"variants":     {"Varian produk", "Satu produk dengan banyak ukuran/warna, masing-masing punya stok sendiri."},
	"options":      {"Pilihan tambahan", "Pilihan saat menjual, mis. tingkat gula, es, express, extra."},
	"materials":    {"Bahan baku & produksi", "Resep, stok bahan, dan modal dari bahan (HPP)."},
	"cashierStock": {"Kasir boleh atur stok", "Kasir bisa mencatat barang masuk, koreksi stok, dan stock opname. Semua perubahan tercatat atas namanya."},
}

var allFeatures = Features{Barcode: true, PriceTiers: true, Variants: true, Options: true, Materials: true}

var defaultFeatures = map[string]Features{
	"UMUM":    allFeatures,
	"RETAIL":  {Barcode: true, PriceTiers: true, Variants: true},
	"GROSIR":  {Barcode: true, PriceTiers: true, Variants: true},
	"CAFE":    {Variants: true, Options: true, Materials: true},
	"LAUNDRY": {Options: true},
	"BENGKEL": {Barcode: true},
	"SALON":   {Options: true},
	"ANTREAN": {},
}

func DefaultFeatures(businessType string) Features {
	if f, ok := defaultFeatures[businessType]; ok {
		return f
	}
	return allFeatures
}

// ParseFeatures: nilai awal jenis usaha digabung dengan pilihan usaha (hanya kunci yang dikenal, nilai boolean).
func ParseFeatures(raw *string, businessType string) Features {
	base := DefaultFeatures(businessType)
	if raw == nil || *raw == "" {
		return base
	}
	var data map[string]any
	if json.Unmarshal([]byte(*raw), &data) != nil {
		return base
	}
	set := func(key string, dst *bool) {
		if v, ok := data[key].(bool); ok {
			*dst = v
		}
	}
	set("barcode", &base.Barcode)
	set("priceTiers", &base.PriceTiers)
	set("variants", &base.Variants)
	set("options", &base.Options)
	set("materials", &base.Materials)
	set("cashierStock", &base.CashierStock)
	return base
}

// MaskFeatures: fitur yang tidak termasuk paket selalu mati.
func MaskFeatures(f Features, p Plan) Features {
	f.PriceTiers = f.PriceTiers && p.FPriceTiers
	f.Variants = f.Variants && p.FVariants
	f.Options = f.Options && p.FOptions
	f.Materials = f.Materials && p.FMaterials
	return f
}

type Terms struct {
	Products   string `json:"products"`
	Product    string `json:"product"`
	ProductNew string `json:"productNew"`
	Customers  string `json:"customers"`
}

// TermsFor: istilah menu sesuai jenis usaha.
func TermsFor(businessType string) Terms {
	t := Terms{Products: "Produk", Product: "produk", ProductNew: "Tambah produk", Customers: "Pelanggan"}
	switch businessType {
	case "CAFE":
		t.Products, t.Product, t.ProductNew = "Menu", "menu", "Tambah menu"
	case "LAUNDRY":
		t.Products, t.Product, t.ProductNew = "Layanan", "layanan", "Tambah layanan"
	case "SALON":
		t.Products, t.Product, t.ProductNew = "Layanan & produk", "layanan", "Tambah layanan"
	case "BENGKEL":
		t.Products, t.Product, t.ProductNew = "Jasa & suku cadang", "jasa/barang", "Tambah jasa/barang"
	}
	return t
}
