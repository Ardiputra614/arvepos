package core

import (
	"path/filepath"
	"testing"

	"posgo/internal/db"
)

func TestSubscriptionLink(t *testing.T) {
	t.Setenv("APP_URL", "https://arvepos.com/")
	if got := SubscriptionLink(); got != "https://arvepos.com/langganan" {
		t.Fatalf("SubscriptionLink = %q", got)
	}
	t.Setenv("APP_URL", "")
	if got := SubscriptionLink(); got != "" {
		t.Fatalf("tanpa APP_URL harus kosong, dapat %q", got)
	}
}

func TestPlayPurchaseInfo(t *testing.T) {
	t.Setenv("APP_URL", "https://www.arvepos.com/")
	if got := PurchaseSite(); got != "arvepos.com" {
		t.Fatalf("PurchaseSite = %q", got)
	}
	d, err := db.Open(filepath.Join(t.TempDir(), "pos.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s := &Store{DB: d}
	if s.PlayPurchaseInfo() {
		t.Fatal("bawaan harus mati")
	}
	if err := s.SetPlayPurchaseInfo(true); err != nil || !s.PlayPurchaseInfo() {
		t.Fatalf("nyalakan: %v", err)
	}
	if err := s.SetPlayPurchaseInfo(false); err != nil || s.PlayPurchaseInfo() {
		t.Fatalf("matikan: %v", err)
	}
}
