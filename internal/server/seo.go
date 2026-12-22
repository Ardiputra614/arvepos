package server

import (
	"encoding/json"
	"encoding/xml"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"posgo/internal/content"
)

// robots.txt dan sitemap.xml (padanan app/robots.ts dan app/sitemap.ts).

func (s *Server) landingEnabled() bool {
	raw := s.store.Setting("landing")
	var v struct {
		Enabled *bool `json:"enabled"`
	}
	if raw != "" && json.Unmarshal([]byte(raw), &v) == nil && v.Enabled != nil {
		return *v.Enabled
	}
	var d struct {
		Enabled bool `json:"enabled"`
	}
	_ = json.Unmarshal(content.DefaultLanding, &d)
	return d.Enabled
}

func (s *Server) robotsTxt(c *gin.Context) {
	base := publicBaseURL(c)
	c.Header("Cache-Control", "public, max-age=3600")
	// Tanpa baris "Host:" (bukan standar; Google mengabaikannya dan validator menandainya sebagai galat).
	c.String(200, "User-agent: *\nAllow: /\nDisallow: /api/\nDisallow: /admin\nDisallow: /antrean/tiket/\nDisallow: /bayar/\nDisallow: /kios-antrean\n\nSitemap: "+base+"/sitemap.xml\n")
}

func (s *Server) sitemapXML(c *gin.Context) {
	base := strings.TrimRight(publicBaseURL(c), "/")
	paths := []string{}
	if s.landingEnabled() {
		paths = append(paths, "/")
	}
	paths = append(paths, "/harga", "/register", "/unduh", "/panduan")
	for _, a := range s.store.Guide().Articles {
		if content.VisibleTo(a, "") {
			paths = append(paths, "/panduan/"+url.PathEscape(a.Slug))
		}
	}
	paths = append(paths, "/kontak", "/faq", "/privasi", "/syarat", "/refund", "/hapus-akun")
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	seen := map[string]bool{}
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		b.WriteString("<url>\n<loc>")
		_ = xml.EscapeText(&b, []byte(base+p))
		b.WriteString("</loc>\n</url>\n")
	}
	b.WriteString("</urlset>\n")
	c.Header("Cache-Control", "public, max-age=3600")
	writeCompressed(c, 200, "application/xml; charset=utf-8", []byte(b.String()), "")
}
