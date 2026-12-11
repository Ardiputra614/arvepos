package core

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"posgo/internal/db"
)

// Lama trial diatur Super Admin; halaman utama dan panduan bawaan ikut angka itu.
func TestTrialDaysSetting(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "pos.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := &Store{DB: d}
	if s.TrialDays() != 14 {
		t.Fatalf("bawaan %d, mau 14", s.TrialDays())
	}
	for _, bad := range []string{"0", "61", "abc", ""} {
		if s.SetTrialDays(bad) == nil {
			t.Fatalf("%q harus ditolak", bad)
		}
	}
	if err := s.SetTrialDays(" 7 "); err != nil || s.TrialDays() != 7 {
		t.Fatalf("simpan 7: %v %d", err, s.TrialDays())
	}
	b, _ := json.Marshal(s.LandingPublic())
	if strings.Contains(string(b), TrialPlaceholder) || !strings.Contains(string(b), "7 hari") {
		t.Fatal("halaman utama belum mengikuti lama trial")
	}
	found := false
	for _, a := range s.GuidePublic().Articles {
		if strings.Contains(a.Title+a.Summary+a.Body, TrialPlaceholder) {
			t.Fatalf("panduan %s masih memuat placeholder", a.Slug)
		}
		found = found || strings.Contains(a.Body, "trial 7 hari")
	}
	if !found {
		t.Fatal("panduan belum mengikuti lama trial")
	}
	// Editor admin tetap melihat placeholder supaya tidak tersimpan sebagai angka.
	raw, _ := json.Marshal(s.Landing())
	if !strings.Contains(string(raw), TrialPlaceholder) {
		t.Fatal("editor halaman utama harus melihat {trialDays}")
	}
}
