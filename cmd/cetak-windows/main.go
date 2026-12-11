// ARVEPoS Cetak: program kecil di komputer kasir (Windows) yang menerima data cetak mentah dari halaman web ARVEPoS
// lalu meneruskannya apa adanya ke printer Windows (antrean RAW). Dengan ini struk termal (ESC/POS) dan nota dot matrix
// (ESC/P) tercetak tanpa driver pabrikan: printer cukup dipasang dengan driver bawaan "Generic / Text Only".
//
// Keamanan: hanya mendengarkan di 127.0.0.1 (tidak bisa diakses dari komputer lain), dan hanya menerima permintaan dari
// alamat web yang diizinkan (bawaan https://arvepos.com; tambah lewat file arvepos-cetak.txt di samping program,
// satu alamat per baris). Situs lain yang dibuka di browser yang sama ditolak.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	version  = "1.0"
	addr     = "127.0.0.1:17777"
	maxBytes = 2 << 20 // 2 MB: jauh di atas struk/nota terbesar
)

// spooler adalah pintu ke printer sistem; di Windows memakai winspool (spool_windows.go).
type spooler interface {
	Printers() (names []string, def string, err error)
	PrintRaw(printer, title string, data []byte) error
}

type server struct {
	spool   spooler
	origins map[string]bool
	mu      sync.Mutex // satu pekerjaan cetak pada satu waktu
}

func loadOrigins(file string) map[string]bool {
	out := map[string]bool{"https://arvepos.com": true, "https://www.arvepos.com": true}
	raw, err := os.ReadFile(file)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(strings.TrimSpace(strings.TrimPrefix(line, "\xef\xbb\xbf")), "/")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "https://") || strings.HasPrefix(line, "http://localhost") || strings.HasPrefix(line, "http://127.0.0.1") {
			out[strings.ToLower(line)] = true
		}
	}
	return out
}

func (s *server) cors(w http.ResponseWriter, r *http.Request) bool {
	origin := strings.ToLower(r.Header.Get("Origin"))
	if origin == "" || !s.origins[origin] {
		http.Error(w, "alamat web ini tidak diizinkan memakai ARVEPoS Cetak", http.StatusForbidden)
		return false
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
	h.Set("Vary", "Origin")
	h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Content-Type")
	h.Set("Access-Control-Allow-Private-Network", "true")
	h.Set("Access-Control-Max-Age", "600")
	h.Set("Cache-Control", "no-store")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func (s *server) status(w http.ResponseWriter, r *http.Request) {
	if !s.cors(w, r) {
		return
	}
	names, def, err := s.spool.Printers()
	if err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if names == nil {
		names = []string{}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "version": version, "printers": names, "default": def})
}

func (s *server) print(w http.ResponseWriter, r *http.Request) {
	if !s.cors(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]any{"ok": false, "error": "pakai POST"})
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxBytes {
		writeJSON(w, 400, map[string]any{"ok": false, "error": "data cetak kosong atau terlalu besar"})
		return
	}
	printer := strings.TrimSpace(r.URL.Query().Get("printer"))
	names, def, err := s.spool.Printers()
	if err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if printer == "" {
		printer = def
	}
	known := false
	for _, n := range names {
		known = known || n == printer
	}
	if !known { // hanya printer yang memang terpasang: nama tidak diteruskan mentah ke sistem
		writeJSON(w, 404, map[string]any{"ok": false, "error": "Printer \"" + printer + "\" tidak ditemukan di Windows. Pilih ulang printernya."})
		return
	}
	title := strings.TrimSpace(r.URL.Query().Get("title"))
	if title == "" || len(title) > 60 {
		title = "ARVEPoS"
	}
	s.mu.Lock()
	err = s.spool.PrintRaw(printer, title, data)
	s.mu.Unlock()
	if err != nil {
		log.Printf("gagal cetak ke %q: %v", printer, err)
		writeJSON(w, 500, map[string]any{"ok": false, "error": "Gagal mengirim ke printer \"" + printer + "\": " + err.Error()})
		return
	}
	log.Printf("tercetak %d byte ke %q (%s)", len(data), printer, title)
	writeJSON(w, 200, map[string]any{"ok": true, "printer": printer, "bytes": len(data)})
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/status", s.status)
	mux.HandleFunc("/print", s.print)
	return mux
}

func main() {
	exe, _ := os.Executable()
	cfg := filepath.Join(filepath.Dir(exe), "arvepos-cetak.txt")
	s := &server{spool: newSpooler(), origins: loadOrigins(cfg)}
	fmt.Println("ARVEPoS Cetak " + version)
	fmt.Println("Biarkan jendela ini terbuka selama kasir dipakai (boleh diperkecil).")
	fmt.Println()
	fmt.Println("Alamat web yang diizinkan:")
	for o := range s.origins {
		fmt.Println("  " + o)
	}
	fmt.Println("(tambah alamat lain di file " + cfg + ", satu per baris)")
	fmt.Println()
	if names, def, err := s.spool.Printers(); err != nil {
		fmt.Println("Daftar printer tidak bisa dibaca:", err)
	} else if len(names) == 0 {
		fmt.Println("Belum ada printer terpasang di Windows. Lihat PANDUAN-PRINTER.md.")
	} else {
		fmt.Println("Printer terpasang:")
		for _, n := range names {
			mark := ""
			if n == def {
				mark = "  (bawaan)"
			}
			fmt.Println("  " + n + mark)
		}
	}
	fmt.Println()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Println("Tidak bisa dijalankan di " + addr + ". Mungkin ARVEPoS Cetak sudah terbuka di jendela lain.")
		fmt.Println("Tekan Enter untuk menutup.")
		fmt.Scanln() //nolint:errcheck
		os.Exit(1)
	}
	fmt.Println("Siap. Buka ARVEPoS di Chrome atau Edge, lalu cetak dari halaman nota.")
	log.SetFlags(log.Ltime)
	log.Fatal(http.Serve(ln, s.handler()))
}
