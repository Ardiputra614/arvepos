package core

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

type promoCaseFile struct {
	Promos []Promo `json:"promos"`
	Cases  []struct {
		Name   string      `json:"name"`
		At     string      `json:"at"`
		Custom float64     `json:"custom"`
		Lines  []PromoLine `json:"lines"`
		Want   struct {
			Prices        []int64         `json:"prices"`
			PromoDiscount int64           `json:"promoDiscount"`
			Spend         int64           `json:"spend"`
			Applied       [][2]any        `json:"applied"`
			Errors        int             `json:"errors"`
			OfferEligible map[string]bool `json:"offerEligible"`
		} `json:"want"`
	} `json:"cases"`
}

// Kasus bersama (testdata/promo_cases.json): aplikasi HP dan web memakai berkas yang sama.
func TestPromoSharedCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/promo_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var f promoCaseFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.Cases {
		at, _ := time.Parse(time.RFC3339, c.At)
		r := ApplyPromos(f.Promos, c.Lines, c.Custom, at)
		bad := func(msg string, got, want any) { t.Errorf("%s: %s: dapat %v, mau %v", c.Name, msg, got, want) }
		if len(r.Prices) != len(c.Want.Prices) {
			bad("prices", r.Prices, c.Want.Prices)
			continue
		}
		for i := range r.Prices {
			if r.Prices[i] != c.Want.Prices[i] {
				bad("prices", r.Prices, c.Want.Prices)
				break
			}
		}
		if r.PromoDiscount != c.Want.PromoDiscount {
			bad("promoDiscount", r.PromoDiscount, c.Want.PromoDiscount)
		}
		if r.Spend != c.Want.Spend {
			bad("spend", r.Spend, c.Want.Spend)
		}
		if len(r.Errors) != c.Want.Errors {
			bad("errors", r.Errors, c.Want.Errors)
		}
		var got [][2]any
		for _, a := range r.Applied {
			got = append(got, [2]any{a.PromoID, float64(a.Amount)})
		}
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(c.Want.Applied)
		if len(c.Want.Applied) == 0 {
			wj = []byte("null")
		}
		if string(gj) != string(wj) {
			bad("applied", string(gj), string(wj))
		}
		for id, want := range c.Want.OfferEligible {
			for _, o := range r.Offers {
				if o.PromoID == id && o.Eligible != want {
					bad("offer "+id, o.Eligible, want)
				}
			}
		}
	}
}
