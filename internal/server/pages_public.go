package server

import (
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Halaman publik: beranda, harga, panduan, privasi, syarat, unduh.

func antreanProductURL() any {
	u := strings.TrimRight(strings.TrimSpace(os.Getenv("ANTREAN_PRODUCT_URL")), "/")
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u
	}
	return nil
}

func publicUser(u *core.CurrentUser) any {
	if u == nil {
		return nil
	}
	return gin.H{"role": u.Role, "businessType": u.BusinessType, "home": core.HomeFor(u.Role), "platform": core.Can(u.Role, core.PermPlatformManage)}
}

func (s *Server) planViews(activeOnly bool) []any {
	plans, _ := s.store.ListPlans(activeOnly)
	out := []any{}
	for _, p := range plans {
		out = append(out, s.store.PlanView(p))
	}
	return out
}

func (s *Server) legalInfo() gin.H {
	brand := s.store.Brand().Name
	contact := mapOfAny(s.store.Landing()["contact"])
	keep, err := strconv.Atoi(os.Getenv("BACKUP_KEEP_DAYS"))
	if err != nil || keep <= 0 {
		keep = 14
	}
	or := func(env string, fallback any) any {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			return v
		}
		if s, ok := fallback.(string); ok && s != "" {
			return s
		}
		return nil
	}
	company := or("LEGAL_COMPANY_NAME", brand)
	eff := or("LEGAL_EFFECTIVE_DATE", "21 Oktober 2026")
	wa := contact["whatsapp"]
	if w, _ := wa.(string); w == "" {
		wa = nil
	}
	return gin.H{"brand": brand, "company": company, "address": or("LEGAL_ADDRESS", contact["address"]), "email": or("SUPPORT_EMAIL", contact["email"]),
		"whatsapp": wa, "effectiveDate": eff, "backupDays": keep}
}

func mapOfAny(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func init() {
	publicPage("home", func(p *pageCtx) (any, error) {
		s := p.s
		land := s.store.LandingPublic()
		if land["enabled"] != true {
			if p.U != nil {
				return nil, pageRedirect(core.HomeFor(p.U.Role))
			}
			return nil, pageRedirect("/login")
		}
		var ai any
		if p.U == nil && s.store.AIPublicEnabled() {
			ai = gin.H{"name": s.store.AISettings().AssistantName}
		}
		return gin.H{"landing": jsonRaw(core.OrderedJSON(core.LandingSchema, land)), "brand": s.store.Brand(), "plans": s.planViews(true), "user": publicUser(p.U),
			"appsAvailable": core.AppsAvailable(), "stores": core.StoreLinks(), "queueProductUrl": antreanProductURL(), "ai": ai,
			"trialDays": s.store.TrialDays()}, nil
	})
	publicPage("harga", func(p *pageCtx) (any, error) {
		return gin.H{"brand": p.s.store.Brand(), "plans": p.s.planViews(true), "user": publicUser(p.U), "base": publicBaseURL(p.c), "trialDays": p.s.store.TrialDays()}, nil
	})
	publicPage("panduan", func(p *pageCtx) (any, error) {
		g := p.s.store.GuidePublic()
		g.SeenDefaults = nil
		return gin.H{"brand": p.s.store.Brand(), "guide": g, "user": publicUser(p.U)}, nil
	})
	// Kerangka halaman Panduan (header, footer, tema halaman utama, asisten AI).
	publicPage("panduan-layout", func(p *pageCtx) (any, error) {
		s := p.s
		land := s.store.Landing()
		var ai any
		name := s.store.AISettings().AssistantName
		if p.U != nil {
			if s.store.AIEnabled() && !p.U.Locked && core.AIAllowedFor(p.U) {
				ai = gin.H{"mode": "app", "name": name}
			}
		} else if s.store.AIPublicEnabled() {
			ai = gin.H{"mode": "public", "name": name}
		}
		return gin.H{"brand": s.store.Brand(), "theme": land["theme"], "accent": land["accent"], "landingEnabled": land["enabled"] == true,
			"user": publicUser(p.U), "ai": ai, "year": p.Now.Year()}, nil
	})
	// Halaman publik ajakan uji coba tertutup Play Store (satu tautan untuk disebar lewat WA/media sosial).
	publicPage("penguji", func(p *pageCtx) (any, error) {
		return gin.H{"brand": p.s.store.Brand(), "beta": p.s.store.BetaPublic()}, nil
	})
	publicPage("kontak", func(p *pageCtx) (any, error) {
		land := p.s.store.Landing()
		ct := mapOfAny(land["contact"])
		title, _ := ct["title"].(string)
		subtitle, _ := ct["subtitle"].(string)
		return gin.H{"brand": p.s.store.Brand(), "contact": p.s.store.PlatformContact(), "title": title, "subtitle": subtitle}, nil
	})
	publicPage("legal", func(p *pageCtx) (any, error) {
		plans, _ := p.s.store.ListPlans(true)
		paid := []any{}
		for _, pl := range plans {
			if !pl.IsFree {
				paid = append(paid, planFull(pl))
			}
		}
		return gin.H{"legal": p.s.legalInfo(), "brand": p.s.store.Brand(), "plans": paid, "free": planFull(p.s.store.FreePlan()), "inactiveDays": core.InactiveDays, "trialDays": p.s.store.TrialDays()}, nil
	})
	publicPage("unduh", func(p *pageCtx) (any, error) {
		return gin.H{"brand": p.s.store.Brand(), "android": core.AndroidDownload(), "stores": core.StoreLinks(), "base": publicBaseURL(p.c)}, nil
	})
	publicPage("solusi-antrean", func(p *pageCtx) (any, error) {
		if u, ok := antreanProductURL().(string); ok {
			return nil, pageRedirect(u)
		}
		return nil, pageRedirect("/")
	})
}
