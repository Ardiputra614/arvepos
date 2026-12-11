package core

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const testSecret = "test-secret-test-secret-test-secret-1234"

// Token sesi buatan versi Next.js (jose) harus terbaca, dan sebaliknya.
func TestSessionCompatibleWithNext(t *testing.T) {
	if tok := os.Getenv("NODE_TOKEN"); tok != "" {
		p, err := VerifySession(testSecret, tok, time.Now())
		if err != nil || p.UserID != "u1" || p.TenantID != "t1" || p.Role != "OWNER" || p.PV != "abc" || p.Jti != "j-1" {
			t.Fatalf("token Next tidak terbaca: %v %+v", err, p)
		}
	}
	tok, err := SignSession(testSecret, SessionPayload{UserID: "u2", TenantID: "t2", Role: "CASHIER", Name: "Ani", PV: "pv"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifySession(testSecret, tok, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifySession(testSecret, tok+"x", time.Now()); err == nil {
		t.Fatal("tanda tangan palsu harus ditolak")
	}
	if _, err := VerifySession(testSecret, tok, time.Now().Add(13*time.Hour)); err == nil {
		t.Fatal("sesi kedaluwarsa harus ditolak")
	}
	if dir := os.Getenv("NEXT_DIR"); dir != "" {
		cmd := exec.Command("node", "-e", `const {jwtVerify}=require("jose");jwtVerify(process.argv[1],new TextEncoder().encode("`+testSecret+`")).then(r=>console.log(r.payload.userId+"|"+r.payload.role)).catch(e=>console.log("GAGAL "+e.message))`, tok)
		cmd.Dir = dir
		out, _ := cmd.CombinedOutput()
		if strings.TrimSpace(string(out)) != "u2|CASHIER" {
			t.Fatalf("Next tidak bisa membaca token Go: %s", out)
		}
	}
}

func TestBcryptCompatible(t *testing.T) {
	if h := os.Getenv("BCRYPT_HASH"); h != "" {
		if !CheckPassword(h, "password123") {
			t.Fatal("hash bcryptjs dari database demo harus cocok")
		}
		if CheckPassword(h, "salah") {
			t.Fatal("password salah harus ditolak")
		}
	}
	if CheckPassword("", "apa saja") {
		t.Fatal("akun tanpa hash tidak boleh lolos")
	}
}

func TestRolesAndAccess(t *testing.T) {
	if !Can("CASHIER", PermPosUse) || Can("CASHIER", PermDashboardView) || Can("OWNER", PermPlatformManage) {
		t.Fatal("matriks izin salah")
	}
	now := time.Now()
	future := now.Add(48 * time.Hour)
	c := &Tenant{Slug: "toko", Plan: "free", CreatedAt: now.Add(-time.Hour)}
	if a := AccessOf(c, now); a.State != "trial" || *a.TrialDaysLeft != TrialDays {
		t.Fatalf("trial: %+v", a)
	}
	c.Plan, c.PlanExpiresAt = "pro", &future
	if AccessOf(c, now).State != "paid" {
		t.Fatal("berlangganan")
	}
	past := now.Add(-time.Hour)
	c.PlanExpiresAt = &past
	if a := AccessOf(c, now); a.State != "free" || !a.EverPaid {
		t.Fatal("langganan habis = Gratis")
	}
}
