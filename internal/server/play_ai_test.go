package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"posgo/internal/core"
)

// Asisten di aplikasi versi Play Store tidak diberi harga paket atau cara bayar; web tetap diberi.
func TestPlayAIWithoutPrices(t *testing.T) {
	s, _, _, u := tripaySetup(t)
	var sent []string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			Messages []struct{ Role, Content string } `json:"messages"`
		}
		_ = json.Unmarshal(raw, &body)
		all := []string{}
		for _, m := range body.Messages {
			all = append(all, m.Content)
		}
		sent = append(sent, strings.Join(all, "\n"))
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Paket Pro Rp99.000 per bulan."}}]}`))
	}))
	defer model.Close()
	t.Setenv("AI_BASE_URL", model.URL)
	t.Setenv("AI_MODEL", "uji")

	question := "Berapa harga paket langganan dan bagaimana cara bayarnya?"
	ask := func(play bool) string {
		if _, _, err := s.store.AskAI(core.ChatOwner{User: u, Play: play}, question, "https://kasir.test"); err != nil {
			t.Fatal(err)
		}
		return sent[len(sent)-1]
	}
	web := ask(false)
	for _, want := range []string{"PAKET (", "/bulan per usaha"} {
		if !strings.Contains(web, want) {
			t.Errorf("web seharusnya memuat %q", want)
		}
	}
	play := ask(true)
	for _, banned := range []string{"PAKET (", "bulan per usaha", "Rp99", "transfer/VA", "QRIS atau virtual account", "kasir.test/panduan", "Cara membayar"} {
		if strings.Contains(play, banned) {
			t.Errorf("Play masih memuat %q", banned)
		}
	}
	if !strings.Contains(play, "harga paket ada di tombol Langganan") {
		t.Error("Play seharusnya mengarahkan ke tombol Langganan")
	}
	if n := len(s.store.ChatHistory(core.ChatOwner{User: u}, 40, core.Now())); n != 4 {
		t.Errorf("riwayat web %d pesan, mau 4", n)
	}
	if n := len(s.store.ChatHistory(core.ChatOwner{User: u, Play: true}, 40, core.Now())); n != 2 {
		t.Errorf("riwayat Play %d pesan, mau 2 (hanya pertanyaan)", n)
	}
}
