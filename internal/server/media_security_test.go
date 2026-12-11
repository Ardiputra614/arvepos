package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mediaRequest(h http.Handler, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	return w
}

func TestLegacyMediaServesConfiguredImagesAndVideos(t *testing.T) {
	root := t.TempDir()
	for _, item := range []struct{ folder, name, body, typ string }{
		{"image", "old-photo.png", "synthetic-image", "image/png"},
		{"video", "old-clip.mp4", "synthetic-video-content", "video/mp4"},
	} {
		if err := os.MkdirAll(filepath.Join(root, item.folder), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, item.folder, item.name), []byte(item.body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("LEGACY_MEDIA_DIR", root)
	h := New(nil, "").Handler()
	for _, item := range []struct{ folder, name, body, typ string }{
		{"image", "old-photo.png", "synthetic-image", "image/png"},
		{"video", "old-clip.mp4", "synthetic-video-content", "video/mp4"},
	} {
		t.Run(item.folder, func(t *testing.T) {
			w := mediaRequest(h, "/media/"+item.folder+"/"+item.name)
			if w.Code != 200 || w.Body.String() != item.body || !strings.HasPrefix(w.Header().Get("Content-Type"), item.typ) {
				t.Fatalf("status=%d type=%q body=%q", w.Code, w.Header().Get("Content-Type"), w.Body.String())
			}
			if w.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
				t.Fatalf("legacy media framing headers: %v", w.Header())
			}
		})
	}
	req := httptest.NewRequest(http.MethodGet, "/media/video/old-clip.mp4", nil)
	req.Header.Set("Range", "bytes=0-8")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusPartialContent || w.Body.String() != "synthetic" {
		t.Fatalf("video range: status=%d body=%q", w.Code, w.Body.String())
	}
}

func TestLegacyMediaDisabledWithoutExplicitDirectory(t *testing.T) {
	t.Setenv("LEGACY_MEDIA_DIR", "")
	w := mediaRequest(New(nil, "").Handler(), "/media/image/example.png")
	if w.Code != 404 {
		t.Fatalf("status=%d, want 404", w.Code)
	}
}

func TestLegacyMediaRejectsTraversalAndSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(outside, []byte("SECRET"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "image"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "image", "linked.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(root, "video")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEGACY_MEDIA_DIR", root)
	h := New(nil, "").Handler()
	for _, target := range []string{
		"/media/image/linked.png", "/media/video/secret.png", "/media/image/../video/secret.png",
		"/media/image/%2e%2e/video/secret.png", "/media/image/%2fsecret.png", "/media/image/secret.txt",
		"/media/image/nested/secret.png",
	} {
		w := mediaRequest(h, target)
		if w.Code == 200 || strings.Contains(w.Body.String(), "SECRET") {
			t.Errorf("%s exposed file: status=%d body=%q", target, w.Code, w.Body.String())
		}
	}
}

func TestExistingPosMediaStillServed(t *testing.T) {
	root := t.TempDir()
	t.Setenv("UPLOAD_DIR", root)
	t.Setenv("LEGACY_MEDIA_DIR", "")
	name := "12345678-1234-1234-1234-123456789abc.png"
	dir := filepath.Join(root, "pos", "shop")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("pos-image"), 0600); err != nil {
		t.Fatal(err)
	}
	w := mediaRequest(New(nil, "").Handler(), "/media/pos/shop/"+name)
	if w.Code != 200 || w.Body.String() != "pos-image" {
		t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
	}
}

func TestAntiFramingHeadersOnWebAPIAndMedia(t *testing.T) {
	t.Setenv("LEGACY_MEDIA_DIR", "")
	h := New(nil, "").Handler()
	for _, target := range []string{"/missing.css", "/api/not-found", "/media/image/missing.png"} {
		w := mediaRequest(h, target)
		if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s X-Frame-Options=%q", target, got)
		}
		if got := w.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
			t.Errorf("%s CSP=%q", target, got)
		}
	}
}

func TestPrintPagesMayBeFramedBySameOriginOnly(t *testing.T) {
	h := New(nil, "").Handler()
	for _, target := range []string{"/queue/abc123/print", "/api/receipt/sale123"} {
		w := mediaRequest(h, target)
		if got := w.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
			t.Errorf("%s X-Frame-Options=%q", target, got)
		}
		if got := w.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'self'") {
			t.Errorf("%s CSP=%q", target, got)
		}
	}
	for _, target := range []string{"/queue/abc123", "/queue/abc123/print/extra", "/api/receipt/a/b"} {
		if printFrameAllowed(target) {
			t.Errorf("%s should not be frameable", target)
		}
	}
}
