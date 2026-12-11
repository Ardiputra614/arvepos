package core

import (
	"encoding/json"
	"os"
	"testing"

	"posgo/internal/content"
)

// Panduan bawaan harus lolos validasi; kalau tidak, Super Admin tidak bisa menyimpan panduan apa pun.
func TestShippedGuideValidates(t *testing.T) {
	raw, err := os.ReadFile("../content/guide.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Guide content.Guide `json:"guide"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(f.Guide)
	var v any
	_ = json.Unmarshal(b, &v)
	if _, msg := ValidateGuide(v, content.Guide{}); msg != "" {
		t.Fatalf("panduan bawaan ditolak: %s", msg)
	}
}
