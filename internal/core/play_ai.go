package core

import (
	"regexp"
	"strings"
)

// Asisten AI untuk aplikasi versi Google Play: tanpa harga paket dan tanpa cara membeli paket di luar Play.

const playPriceRule = "Di aplikasi ini jangan pernah menyebut harga atau biaya paket, diskon, promo, atau cara membeli, membayar, atau memperpanjang paket, " +
	"dan jangan mengarahkan ke situs web atau kontak untuk itu. Bila ditanya harga, cukup jawab: harga paket ada di tombol Langganan."

func playSubscriptionLine(a Access, planName string) string {
	switch a.State {
	case "trial":
		end := "-"
		if a.TrialEndsAt != nil {
			end = dateLong(*a.TrialEndsAt)
		}
		return "Status paket: masa trial, fitur setara paket " + planName + ", berakhir " + end + "."
	case "paid":
		until := ", tanpa batas waktu"
		if a.EndsAt != nil {
			until = ", aktif sampai " + dateLong(*a.EndsAt)
		}
		return "Status paket: " + planName + until + "."
	}
	return "Status paket: Gratis."
}

// planPriceTalk mengenali kalimat yang menyebut harga paket, mis. "Paket Pro Rp99.000" atau "Basic: Rp49.000/bulan".
func (s *Store) planPriceTalk() *regexp.Regexp {
	names := []string{}
	plans, _ := s.ListPlans(true)
	for _, p := range plans {
		if n := strings.TrimSpace(p.Name); n != "" {
			names = append(names, regexp.QuoteMeta(n))
		}
	}
	// Tanpa nama paket, pola "(a^)" tidak pernah cocok.
	name := "a^"
	if len(names) > 0 {
		name = strings.Join(names, "|")
	}
	return regexp.MustCompile(`(?i)\b(langganan|paket (` + name + `))\b[^\n]*\bRp ?\d` +
		`|\b(` + name + `)\b[^\n]*\bRp ?\d[\d.,]*\s*(/|per )\s*(bulan|tahun)` +
		`|bulan per usaha`)
}
