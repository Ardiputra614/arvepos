package server

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// Data halaman dan layar (JSON) dikompres gzip. Katalog kasir 400 produk sekitar 160 KB, menjadi sekitar 15 KB:
// terasa di jaringan HP. Berkas statis punya jalurnya sendiri (spa_perf.go).

const minCompressJSON = 1024

var gzipWriters = sync.Pool{New: func() any {
	w, _ := gzip.NewWriterLevel(nil, gzip.BestSpeed)
	return w
}}

// jsonBuffer menahan jawaban JSON sampai selesai supaya bisa dikompres. Jawaban lain diteruskan langsung.
type jsonBuffer struct {
	gin.ResponseWriter
	buf     bytes.Buffer
	decided bool
	hold    bool
}

func (w *jsonBuffer) decide() {
	if w.decided {
		return
	}
	w.decided = true
	h := w.Header()
	w.hold = strings.HasPrefix(h.Get("Content-Type"), "application/json") && h.Get("Content-Encoding") == ""
}

func (w *jsonBuffer) Write(b []byte) (int, error) {
	if w.decide(); w.hold {
		return w.buf.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

func (w *jsonBuffer) WriteString(s string) (int, error) { return w.Write([]byte(s)) }

// flush mengirim jawaban yang ditahan, dikompres bila cukup besar.
func (w *jsonBuffer) flush() {
	if !w.hold {
		return
	}
	b := w.buf.Bytes()
	h := w.Header()
	h.Add("Vary", "Accept-Encoding")
	if len(b) < minCompressJSON {
		_, _ = w.ResponseWriter.Write(b)
		return
	}
	h.Set("Content-Encoding", "gzip")
	h.Del("Content-Length")
	z := gzipWriters.Get().(*gzip.Writer)
	z.Reset(w.ResponseWriter)
	_, _ = z.Write(b)
	_ = z.Close()
	gzipWriters.Put(z)
}

// compressJSON: hanya permintaan baca ke API oleh klien yang menerima gzip. Realtime (SSE) tidak disentuh.
func compressJSON(c *gin.Context) {
	p := c.Request.URL.Path
	if c.Request.Method != http.MethodGet || !strings.HasPrefix(p, "/api/") || strings.HasSuffix(p, "/events") || !acceptsGzip(c) {
		c.Next()
		return
	}
	w := &jsonBuffer{ResponseWriter: c.Writer}
	c.Writer = w
	c.Next()
	c.Writer = w.ResponseWriter
	w.flush()
}
