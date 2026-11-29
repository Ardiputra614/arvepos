package core

import (
	"crypto/sha1"
	"encoding/hex"
	"testing"
	"time"
)

// Tanda tangan harus sama dengan versi Next.js (lib/cloudinary.ts signSocialUpload).
func TestSignSocialUpload(t *testing.T) {
	t.Setenv("CLOUDINARY_CLOUD_NAME", "demo-cloud")
	t.Setenv("CLOUDINARY_API_KEY", "kunci")
	t.Setenv("CLOUDINARY_API_SECRET", "rahasia-cloud")
	now := time.UnixMilli(1_760_000_000_000)
	id := "arvepos-social/550e8400-e29b-41d4-a716-446655440000"
	sum := func(s string) string { h := sha1.Sum([]byte(s)); return hex.EncodeToString(h[:]) }
	d := SignSocialUpload("image", id, "dynamic", now)
	if d["signature"] != sum("allowed_formats=jpg,jpeg,png,webp,gif&asset_folder=arvepos-social&public_id="+id+"&timestamp=1760000000rahasia-cloud") || d["assetFolder"] != "arvepos-social" {
		t.Fatalf("dinamis: %v", d)
	}
	f := SignSocialUpload("image", id, "fixed", now)
	if f["signature"] != sum("allowed_formats=jpg,jpeg,png,webp,gif&public_id="+id+"&timestamp=1760000000rahasia-cloud") || f["assetFolder"] != nil {
		t.Fatalf("fixed: %v", f)
	}
	if SignSocialUpload("image", "pos/lain/550e8400-e29b-41d4-a716-446655440000", "fixed", now) != nil {
		t.Fatal("folder lain harus ditolak")
	}
	if _, err := CreateSocialDraft("https://res.cloudinary.com/demo-cloud/image/upload/a.jpg", "c1", "x"); err == nil {
		t.Fatal("tanpa Buffer harus ditolak")
	}
}
