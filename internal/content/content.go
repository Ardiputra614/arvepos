// Package content: isi bawaan panduan dan halaman utama (diekspor dari versi Next.js, sekarang dirawat di sini).
package content

import (
	_ "embed"
	"encoding/json"
)

//go:embed guide.json
var guideJSON []byte

//go:embed landing.json
var landingJSON []byte

type GuideArticle struct {
	Slug          string   `json:"slug"`
	Category      string   `json:"category"`
	Title         string   `json:"title"`
	Summary       string   `json:"summary"`
	Body          string   `json:"body"`
	Image         string   `json:"image"`
	Roles         []string `json:"roles"`
	BusinessTypes []string `json:"businessTypes"`
}

type Guide struct {
	Title        string         `json:"title"`
	Intro        string         `json:"intro"`
	Articles     []GuideArticle `json:"articles"`
	SeenDefaults []string       `json:"seenDefaults,omitempty"`
}

var (
	DefaultGuide      Guide
	AddedDefaultSlugs []string
	// DefaultLanding: isi bawaan halaman utama (struktur bebas, dibaca halaman publik).
	DefaultLanding json.RawMessage
	Themes         json.RawMessage
	SectionKeys    []string
	SectionLabel   map[string]string
)

func init() {
	var g struct {
		Guide             Guide    `json:"guide"`
		AddedDefaultSlugs []string `json:"addedDefaultSlugs"`
	}
	if err := json.Unmarshal(guideJSON, &g); err != nil {
		panic("guide.json rusak: " + err.Error())
	}
	DefaultGuide, AddedDefaultSlugs = g.Guide, g.AddedDefaultSlugs
	var l struct {
		Landing      json.RawMessage   `json:"landing"`
		Themes       json.RawMessage   `json:"themes"`
		SectionKeys  []string          `json:"sectionKeys"`
		SectionLabel map[string]string `json:"sectionLabel"`
	}
	if err := json.Unmarshal(landingJSON, &l); err != nil {
		panic("landing.json rusak: " + err.Error())
	}
	DefaultLanding, Themes, SectionKeys, SectionLabel = l.Landing, l.Themes, l.SectionKeys, l.SectionLabel
}

var queueOnlyCategories = []string{"Mulai", "Antrean", "Tim & cabang", "Pengaturan & langganan"}

func has(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func IsAdminOnly(a GuideArticle) bool {
	if len(a.Roles) == 0 {
		return false
	}
	for _, r := range a.Roles {
		if r != "SUPERADMIN" {
			return false
		}
	}
	return true
}

func VisibleTo(a GuideArticle, role string) bool { return !IsAdminOnly(a) || role == "SUPERADMIN" }

// RelevantFor: artikel untuk peran dan jenis usaha tertentu ("" = pengunjung / semua).
func RelevantFor(a GuideArticle, role, businessType string) bool {
	if !VisibleTo(a, role) {
		return false
	}
	if role == "SUPERADMIN" {
		return true
	}
	roleOk := role == "" || len(a.Roles) == 0 || has(a.Roles, role)
	typeOk := businessType == "" || has(a.BusinessTypes, businessType) ||
		(len(a.BusinessTypes) == 0 && (businessType != "ANTREAN" || has(queueOnlyCategories, a.Category)))
	return roleOk && typeOk
}

// WithNewDefaults: panduan tersimpan tetap mendapat artikel bawaan baru, kecuali yang sudah pernah dilihat lalu dihapus.
func WithNewDefaults(c Guide) Guide {
	have := map[string]bool{}
	for _, a := range c.Articles {
		have[a.Slug] = true
	}
	seen := map[string]bool{}
	if c.SeenDefaults != nil {
		for _, s := range c.SeenDefaults {
			seen[s] = true
		}
	} else {
		for _, a := range DefaultGuide.Articles {
			if !has(AddedDefaultSlugs, a.Slug) {
				seen[a.Slug] = true
			}
		}
	}
	out := c
	for _, a := range DefaultGuide.Articles {
		if !have[a.Slug] && !seen[a.Slug] {
			out.Articles = append(append([]GuideArticle{}, out.Articles...), a)
			have[a.Slug] = true
		}
	}
	return out
}
