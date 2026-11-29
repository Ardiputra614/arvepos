package server

import (
	"os"
	"strings"
	"testing"
)

// Penanda judul di web/index.html harus ada tepat sekali, kalau tidak judul dan meta SEO tidak terpasang.
func TestIndexTitlePlaceholder(t *testing.T) {
	b, err := os.ReadFile("../../web/index.html")
	if err != nil {
		t.Skip(err)
	}
	if n := strings.Count(string(b), "<title>Kasir</title>"); n != 1 {
		t.Fatalf("penanda <title>Kasir</title> muncul %d kali di web/index.html, harus 1", n)
	}
}
