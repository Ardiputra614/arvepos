package core

import (
	"path/filepath"
	"testing"

	"posgo/internal/db"
)

// Program penguji: tautan Google Grup tervalidasi, ikut ke status toko dan halaman publik /penguji.
func TestBetaGroupConfig(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "pos.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := &Store{DB: d}

	if s.BetaPublic() != nil {
		t.Fatal("program belum dibuka: halaman publik harus kosong")
	}
	for _, bad := range []string{"https://example.com/g/x", "http://groups.google.com/g/arvepos", "https://groups.google.com/g/a b", `https://groups.google.com/g/a"x`} {
		if err := s.SaveBetaConfig(true, "", bad); err == nil {
			t.Fatalf("tautan grup %q harus ditolak", bad)
		}
	}
	if err := s.SaveBetaConfig(true, "https://play.google.com/apps/testing/com.arvepos.pos", " https://groups.google.com/g/arvepos/ "); err != nil {
		t.Fatal(err)
	}
	c := s.BetaConfig()
	if c.Group != "https://groups.google.com/g/arvepos" || c.Link != "https://play.google.com/apps/testing/com.arvepos.pos" || !c.Enabled {
		t.Fatalf("config tersimpan salah: %+v", c)
	}
	pub := s.BetaPublic()
	if pub == nil || pub["group"] != c.Group || pub["link"] != c.Link {
		t.Fatalf("halaman publik: %+v", pub)
	}
	if st := s.BetaStatus("tidak-ada"); st == nil || st["group"] != c.Group {
		t.Fatalf("status toko tanpa grup: %+v", st)
	}
	// Konfigurasi lama (tanpa grup) tetap terbaca.
	if err := s.SetSetting("beta_test", `{"enabled":true,"link":"https://play.google.com/apps/testing/x"}`); err != nil {
		t.Fatal(err)
	}
	if c := s.BetaConfig(); c.Group != "" || !c.Enabled {
		t.Fatalf("konfigurasi lama: %+v", c)
	}
	if err := s.SaveBetaConfig(false, "", ""); err != nil || s.BetaPublic() != nil {
		t.Fatal("program ditutup: halaman publik harus kosong")
	}
}
