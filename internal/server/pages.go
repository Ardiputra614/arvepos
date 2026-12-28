package server

import (
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Data halaman web (padanan server component Next.js): GET /api/web/page/<halaman>?<query>.
// Balasan: { data } | { redirect }. Izin halaman diperiksa di sini, sama seperti requirePermission/requireUser.

type pageRedirect string

func (e pageRedirect) Error() string { return "redirect " + string(e) }

type pageCtx struct {
	s   *Server
	c   *gin.Context
	U   *core.CurrentUser
	Now time.Time
}

func (p *pageCtx) Q(k string) string { return p.c.Query(k) }

// requirePerm: tanpa izin → ke halaman awal perannya.
func (p *pageCtx) requirePerm(perm string) error {
	if !core.UserCan(p.U, perm) {
		return pageRedirect(core.HomeFor(p.U.Role))
	}
	return nil
}

type pageFn func(p *pageCtx) (any, error)

type pageDef struct {
	fn     pageFn
	public bool // boleh tanpa login (U bisa nil)
}

var pages = map[string]pageDef{}

func page(name string, fn pageFn)       { pages[name] = pageDef{fn: fn} }
func publicPage(name string, fn pageFn) { pages[name] = pageDef{fn: fn, public: true} }

func (s *Server) webPage(c *gin.Context) {
	name := strings.Trim(c.Param("name"), "/")
	def, ok := pages[name]
	if !ok {
		c.JSON(404, gin.H{"error": "Halaman tidak ditemukan"})
		return
	}
	u := s.optionalUser(c)
	if u == nil && !def.public {
		c.JSON(200, gin.H{"redirect": "/login"})
		return
	}
	if u != nil {
		if ok, retry := s.limit.Hit("web:page:"+u.ID, 300, time.Minute); !ok {
			c.Header("Retry-After", itoa(retry))
			c.JSON(429, gin.H{"error": "Terlalu banyak permintaan. Coba lagi sebentar lagi."})
			return
		}
	} else if ok, _ := s.limit.Hit("web:page:ip:"+clientIP(c), 240, time.Minute); !ok {
		c.JSON(429, gin.H{"error": "Terlalu banyak permintaan. Coba lagi sebentar lagi."})
		return
	}
	noStore(c)
	data, err := def.fn(&pageCtx{s: s.reading(c), c: c, U: u, Now: core.Now()})
	if err != nil {
		var rd pageRedirect
		if errors.As(err, &rd) {
			c.JSON(200, gin.H{"redirect": string(rd)})
			return
		}
		var be core.BusinessError
		if errors.As(err, &be) {
			c.JSON(404, gin.H{"error": be.Error()})
			return
		}
		slog.Error("[web] data halaman gagal", "page", name, "err", err)
		c.JSON(500, gin.H{"error": "Halaman gagal dimuat. Coba lagi."})
		return
	}
	c.JSON(200, gin.H{"data": data})
}

// parMap: isi beberapa bagian halaman yang tidak saling bergantung secara bersamaan (lihat core.Par).
func parMap(load map[string]func() any) gin.H {
	out := make(gin.H, len(load))
	var mu sync.Mutex
	fns := make([]func(), 0, len(load))
	for k, fn := range load {
		fns = append(fns, func() {
			v := fn()
			mu.Lock()
			out[k] = v
			mu.Unlock()
		})
	}
	core.Par(fns...)
	return out
}

func accessJSON(a core.Access) gin.H {
	return gin.H{"state": a.State, "trialEndsAt": jsTime(a.TrialEndsAt), "trialDaysLeft": a.TrialDaysLeft, "endsAt": jsTime(a.EndsAt), "freeSince": jsTime(a.FreeSince), "everPaid": a.EverPaid}
}

func jsTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return core.JSTime(*t)
}

func userJSON(u *core.CurrentUser) gin.H {
	if u == nil {
		return nil
	}
	f := core.Features{}
	if u.Features != nil {
		f = *u.Features
	}
	return gin.H{"id": u.ID, "tenantId": u.TenantID, "tenantName": u.TenantName, "name": u.Name, "email": u.Email, "role": u.Role, "businessType": u.BusinessType,
		"planName": u.PlanName, "planCode": u.PlanCode, "locked": u.Locked, "features": f, "taxRate": u.TaxRate,
		"serviceRate": u.ServiceRate, "serviceLabel": u.ServiceLabel}
}
