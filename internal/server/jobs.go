package server

import (
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"posgo/internal/core"
)

// Tugas berkala di proses server (sama dengan startSubscriptionScheduler di versi Next):
//   - tiap jam (mulai 30 detik): ringkasan WA harian, pengingat penarikan, hapus riwayat AI lama, tugas langganan;
//   - tiap 30 detik: cek status topup PENDING ke VIP-Reseller;
//   - tiap 10 menit (mulai 15 detik): salin katalog produk VIP;
//   - tiap 15 menit (mulai 20 detik): saldo VIP-Reseller;
//   - tiap 2 menit: cocokkan tagihan langganan dan isi saldo topup dengan iPaymu/Tripay, dan baca perpanjangan
//     langganan Google Play;
//   - tiap 30 menit (mulai 45 detik): ringkasan harian ke ARVE Agent, sekali sehari, hanya bila
//     ARVE_AGENT_REPORT_URL dan ARVE_AGENT_REPORT_TOKEN diisi.
// Matikan dengan DISABLE_SUBSCRIPTION_JOBS=1 (mis. bila menjalankan beberapa proses server).

var jobsOnce sync.Once

func (s *Server) StartJobs() {
	if os.Getenv("DISABLE_SUBSCRIPTION_JOBS") == "1" {
		return
	}
	jobsOnce.Do(func() {
		st := s.store
		every(30*time.Second, time.Hour, "langganan", func() {
			now := core.Now()
			st.SendDailySummaries(now)
			st.SendDailyPushSummaries(now)
			st.RemindLowTopupBalance(now)
			st.SendWeeklyRecap(now)
			st.PrunePushSent(now)
			st.RemindPendingWithdrawals(now)
			st.PruneAIMessages(now)
			r := st.RunSubscriptionJobs(now)
			if r.Notices > 0 || len(r.Deleted) > 0 {
				d := strings.Join(r.Deleted, ", ")
				if d == "" {
					d = "-"
				}
				slog.Info("[langganan] selesai", "pemberitahuan", r.Notices, "dihapus", d)
			}
		})
		every(30*time.Second, 30*time.Second, "topup-status", func() { st.SyncPendingTopups(20) })
		every(15*time.Second, 10*time.Minute, "topup-katalog", func() {
			if !st.TopupEnabled() {
				return
			}
			if r, err := st.SyncTopupProducts(); err != nil {
				slog.Error("[topup] sinkron katalog gagal", "err", err)
			} else if len(r.Errors) > 0 {
				slog.Error("[topup] sinkron katalog sebagian gagal", "err", strings.Join(r.Errors, "; "))
			}
		})
		every(20*time.Second, 15*time.Minute, "saldo-vip", func() {
			if !st.TopupEnabled() {
				return
			}
			st.CheckVipBalance(nil, core.Now())
		})
		every(45*time.Second, 30*time.Minute, "laporan-agent", func() {
			if err := st.SendArveReports(core.Now()); err != nil {
				slog.Error("[laporan-agent] kirim ringkasan gagal", "err", err)
			}
		})
		every(2*time.Minute, 2*time.Minute, "pembayaran", func() {
			now := core.Now()
			// Tandai tagihan yang lewat batas bayar, juga saat gateway belum diatur.
			st.ExpireStalePayments(now)
			st.ExpireStaleDeposits(now)
			if _, paid := st.ReconcileDepositTopups("", now); paid > 0 {
				slog.Info("[pembayaran] isi saldo topup lunas lewat pengecekan berkala", "jumlah", paid)
			}
			if _, paid := st.ReconcilePayments("", now); paid > 0 {
				slog.Info("[pembayaran] tagihan lunas lewat pengecekan berkala", "jumlah", paid)
			}
			st.ReconcilePlaySubscriptions(now)
		})
	})
}

// every: jalankan fn setelah first, lalu tiap interval. Satu putaran tidak tumpang tindih dengan putaran
// berikutnya, dan panic di dalam fn dicatat tanpa menghentikan server.
func every(first, interval time.Duration, name string, fn func()) {
	go func() {
		run := func() {
			defer func() {
				if r := recover(); r != nil {
					slog.Error("tugas berkala gagal", "tugas", name, "panic", r)
				}
			}()
			fn()
		}
		time.Sleep(first)
		run()
		t := time.NewTicker(interval)
		defer t.Stop()
		for range t.C {
			run()
		}
	}()
}
