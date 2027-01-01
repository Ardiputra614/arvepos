package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"posgo/internal/core"
)

// Halaman publik antrean (layar TV, ambil nomor, status tiket), gambar lokal, struk web, pesanan berjalan, unduh APK.

func noStore(c *gin.Context) { c.Header("Cache-Control", "no-store") }

func (s *Server) publicQueueBoard(c *gin.Context) {
	t := s.store.TenantByQueueKey(c.Param("key"))
	if t == nil {
		c.JSON(404, gin.H{"error": "Antrean tidak ditemukan"})
		return
	}
	noStore(c)
	c.JSON(200, s.store.PublicBoard(t, core.Now()))
}

func (s *Server) publicQueueTicket(c *gin.Context) {
	t := s.store.PublicTicket(c.Param("token"), core.Now())
	if t == nil {
		c.JSON(404, gin.H{"error": "Tiket tidak ditemukan"})
		return
	}
	noStore(c)
	c.JSON(200, t)
}

// publicGuard: formulir publik hanya dari situs ini sendiri (mencegah situs lain membanjiri antrean).
func publicGuard(c *gin.Context) bool {
	if !sameOrigin(c) || c.GetHeader("X-Requested-With") == "" {
		c.JSON(403, gin.H{"error": "Asal permintaan tidak dikenal."})
		return false
	}
	return true
}

func (s *Server) publicQueueTake(c *gin.Context) {
	if !publicGuard(c) {
		return
	}
	key := c.Param("key")
	if ok, _ := s.limit.Hit("antre:"+key+":"+clientIP(c), 5, 10*time.Minute); !ok {
		c.JSON(422, gin.H{"error": "Terlalu banyak percobaan. Coba lagi beberapa menit lagi."})
		return
	}
	f := s.webBody(c)
	// Kolom jebakan untuk bot: manusia tidak melihat dan tidak mengisinya.
	if strings.TrimSpace(f["website"]) != "" {
		c.JSON(422, gin.H{"error": "Permintaan ditolak."})
		return
	}
	var in core.TicketInput
	limits := []struct {
		key string
		max int
		dst **string
	}{{"customerName", 60, &in.CustomerName}, {"phone", 20, &in.Phone}, {"note", 200, &in.Note}, {"vehiclePlate", 15, &in.VehiclePlate}, {"staff", 40, &in.Staff}, {"service", 40, &in.Service}}
	for _, l := range limits {
		v := strings.TrimSpace(f[l.key])
		if v == "" {
			continue
		}
		if core.JSLen(v) > l.max {
			c.JSON(422, gin.H{"error": ticketFieldMsg[l.key]})
			return
		}
		vv := v
		*l.dst = &vv
	}
	t, tenant, err := s.store.TakeTicketOnline(key, in, core.Now())
	if err != nil {
		c.JSON(422, gin.H{"error": err.Error()})
		return
	}
	s.afterTicketCreated(tenant, t)
	s.store.PushOnlineTicket(tenant.ID, core.TicketLabel(t.Prefix, t.Number), t)
	c.JSON(201, gin.H{"ok": "Nomor antrean dibuat", "ticket": gin.H{"id": t.ID, "label": core.TicketLabel(t.Prefix, t.Number), "token": t.PublicToken}})
}

func (s *Server) publicQueueCancel(c *gin.Context) {
	if !publicGuard(c) {
		return
	}
	if ok, _ := s.limit.Hit("batal:"+clientIP(c), 10, 10*time.Minute); !ok {
		c.JSON(422, gin.H{"error": "Terlalu banyak percobaan."})
		return
	}
	if _, err := s.store.CancelByCustomer(c.Param("token"), core.Now()); err != nil {
		c.JSON(422, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"ok": "Antrean dibatalkan"})
}

// Saluran realtime publik: dibatasi per IP supaya satu pihak tidak menghabiskan jatah layar sebuah usaha.
const maxPublicStreamsPerIP = 12

var (
	pubMu      sync.Mutex
	pubStreams = map[string]int{}
)

func (s *Server) publicStream(c *gin.Context, tenantID string) {
	ip := clientIP(c)
	pubMu.Lock()
	if pubStreams[ip] >= maxPublicStreamsPerIP {
		pubMu.Unlock()
		c.JSON(429, gin.H{"error": "Terlalu banyak layar terbuka."})
		return
	}
	pubStreams[ip]++
	pubMu.Unlock()
	defer func() {
		pubMu.Lock()
		if pubStreams[ip]--; pubStreams[ip] <= 0 {
			delete(pubStreams, ip)
		}
		pubMu.Unlock()
	}()
	s.stream(c, tenantID, map[string]bool{"queue": true})
}

func (s *Server) publicQueueEvents(c *gin.Context) {
	t := s.store.TenantByQueueKey(c.Param("key"))
	if t == nil {
		c.JSON(404, gin.H{"error": "Antrean tidak ditemukan"})
		return
	}
	s.publicStream(c, t.ID)
}

func (s *Server) publicTicketEvents(c *gin.Context) {
	id := s.store.TenantOfToken(c.Param("token"))
	if id == "" {
		c.JSON(404, gin.H{"error": "Tiket tidak ditemukan"})
		return
	}
	s.publicStream(c, id)
}

// ---------- Upload gambar lokal dan penyajiannya ----------

const maxUploadsPerFolderDay = 1000

func uploadErr(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": gin.H{"message": msg}})
}

func (s *Server) uploadImage(c *gin.Context) {
	if ok, _ := s.limit.Hit("upload-local:"+clientIP(c), 60, time.Minute); !ok {
		uploadErr(c, 429, "Terlalu banyak upload. Coba lagi sebentar lagi.")
		return
	}
	if c.Request.ContentLength > core.MaxUploadBytes+64*1024 {
		uploadErr(c, 413, "Ukuran gambar maksimal 5 MB.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, core.MaxUploadBytes+64*1024)
	mr, err := c.Request.MultipartReader()
	if err != nil {
		uploadErr(c, 400, "Format upload tidak valid.")
		return
	}
	var ticket string
	var data []byte
	var hasFile, tooBig bool
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			if strings.Contains(err.Error(), "too large") {
				uploadErr(c, 413, "Ukuran gambar maksimal 5 MB.")
			} else {
				uploadErr(c, 400, "Format upload tidak valid.")
			}
			return
		}
		switch p.FormName() {
		case "ticket":
			b, _ := io.ReadAll(io.LimitReader(p, 4096))
			ticket = string(b)
		case "file":
			hasFile = true
			data, err = readPart(p, core.MaxUploadBytes)
			if err != nil {
				tooBig = err == errTooBig
				if !tooBig {
					uploadErr(c, 400, "Format upload tidak valid.")
					return
				}
			}
		}
		p.Close()
	}
	folder := ""
	if ticket != "" {
		folder = core.VerifyTicket(s.secret, ticket, core.Now())
	}
	if folder == "" {
		uploadErr(c, 403, "Izin upload kedaluwarsa. Pilih gambar lagi.")
		return
	}
	if !hasFile {
		uploadErr(c, 400, "File gambar tidak ada.")
		return
	}
	if tooBig {
		uploadErr(c, 413, "Ukuran gambar maksimal 5 MB.")
		return
	}
	// Batas harian per folder (satu toko), supaya penyimpanan tidak bisa dipenuhi lewat satu akun.
	if ok, _ := s.limit.Hit("upload-folder:"+folder, maxUploadsPerFolderDay, 24*time.Hour); !ok {
		uploadErr(c, 429, "Batas unggah gambar hari ini sudah tercapai. Coba lagi besok.")
		return
	}
	url, err := core.SaveImage(folder, data)
	if err != nil {
		uploadErr(c, 422, err.Error())
		return
	}
	c.JSON(201, gin.H{"secure_url": url})
}

type tooBigErr struct{}

func (tooBigErr) Error() string { return "too big" }

var errTooBig error = tooBigErr{}

func readPart(p *multipart.Part, max int) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(p, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, errTooBig
	}
	return b, nil
}

func (s *Server) mediaFile(c *gin.Context) {
	segs := strings.Split(strings.TrimPrefix(c.Param("path"), "/"), "/")
	if len(segs) == 2 && (segs[0] == "image" || segs[0] == "video") {
		s.legacyMediaFile(c, segs[0], segs[1])
		return
	}
	data, typ, err := core.ReadMedia(segs)
	if errors.Is(err, core.ErrMediaNotFound) {
		c.String(404, "Tidak ditemukan")
		return
	}
	if err != nil {
		slog.Error("baca gambar dari R2 gagal", "err", err)
		c.String(502, "Gambar belum bisa dimuat")
		return
	}
	h := c.Writer.Header()
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	c.Data(200, typ, data)
}

// ---------- Sesi browser ----------

func (s *Server) webReceipt(c *gin.Context) {
	u := s.optionalUser(c)
	if u == nil {
		c.String(401, "Sesi berakhir, silakan login kembali.")
		return
	}
	var d *core.ReceiptData
	var err error
	if id := c.Query("kiriman"); id != "" { // surat jalan satu kiriman
		if d, err = s.store.DeliveryNoteFor(u, c.Param("saleId"), id); err == nil && d != nil {
			writeNota(c, d, "surat-jalan")
			return
		}
	} else {
		d, err = s.store.ReceiptFor(u, c.Param("saleId"))
	}
	if err != nil || d == nil {
		c.String(404, "Struk tidak ditemukan")
		return
	}
	if doc := notaDoc(c); doc != "" {
		writeNota(c, d, doc)
		return
	}
	width := 80
	if n, _ := strconv.ParseFloat(c.Query("width"), 64); n == 58 {
		width = 58
	}
	noStore(c)
	density, _ := strconv.Atoi(c.Query("density")) // 1 tipis, 2 lebih tipis (pilihan di tombol Cetak Bluetooth)
	c.Data(200, "application/octet-stream", core.WithDensity(core.BuildReceipt(*d, width), density))
}

func (s *Server) webActiveOrders(c *gin.Context) {
	u := s.optionalUser(c)
	if u == nil || !core.Can(u.Role, core.PermPosUse) || u.Locked {
		c.JSON(403, gin.H{"error": "Tidak punya izin"})
		return
	}
	c.JSON(200, s.store.ActiveOrdersFor(u.TenantID, core.Now(), 30))
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]+`)

func (s *Server) downloadAndroid(c *gin.Context) {
	url, local := core.AndroidTarget()
	if url != "" {
		c.Redirect(302, url)
		return
	}
	if local == nil {
		c.Data(404, "text/plain; charset=utf-8", []byte("Aplikasi Android belum tersedia untuk diunduh."))
		return
	}
	name := nonAlnum.ReplaceAllString(s.store.Brand().Name, "")
	if name == "" {
		name = "Kasir"
	}
	if v, ok := core.ApkVersion(local.File).(string); ok {
		name += "-" + v
	}
	f, err := os.Open(local.File)
	if err != nil {
		c.Data(404, "text/plain; charset=utf-8", []byte("Aplikasi Android belum tersedia untuk diunduh."))
		return
	}
	defer f.Close()
	h := c.Writer.Header()
	h.Set("Content-Disposition", `attachment; filename="`+name+`.apk"`)
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Content-Type-Options", "nosniff")
	c.DataFromReader(200, local.Size, "application/vnd.android.package-archive", f, nil)
}

// downloadPrintHelper: GET /unduh/cetak-windows. Program bantu cetak untuk Windows (arvepos-cetak.exe), ditaruh admin
// di folder unduhan (DOWNLOAD_DIR) berdampingan dengan APK.
// Tautannya sengaja tidak dipajang di web (file .exe tanpa tanda tangan digital sering diperingatkan Windows/antivirus);
// admin bisa mengirim alamat ini atau file-nya langsung ke toko yang butuh.
func (s *Server) downloadPrintHelper(c *gin.Context) {
	f, err := os.Open(filepath.Join(core.DownloadDir(), "arvepos-cetak.exe"))
	if err != nil {
		c.Data(404, "text/plain; charset=utf-8", []byte("ARVEPoS Cetak untuk Windows belum tersedia di server ini. Minta file arvepos-cetak.exe ke admin."))
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		c.Data(404, "text/plain; charset=utf-8", []byte("ARVEPoS Cetak untuk Windows belum tersedia di server ini."))
		return
	}
	h := c.Writer.Header()
	h.Set("Content-Disposition", `attachment; filename="arvepos-cetak.exe"`)
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Content-Type-Options", "nosniff")
	c.DataFromReader(200, st.Size(), "application/octet-stream", f, nil)
}

var _ = json.Marshal

// webExport: GET /api/export/{report|sales|products|customers|queue} (sesi browser).
func (s *Server) webExport(c *gin.Context) {
	kind := c.Param("kind")
	perm, ok := core.ExportPermission[kind]
	if !ok {
		c.String(404, "Tidak ditemukan")
		return
	}
	u := s.optionalUser(c)
	if u == nil {
		c.String(401, "Sesi berakhir, silakan login kembali.")
		return
	}
	if !core.Can(u.Role, perm) {
		c.String(403, "Kamu tidak punya izin untuk ekspor ini.")
		return
	}
	name, body := s.store.ExportCSV(u, kind, c.Query, core.Now())
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	noStore(c)
	c.Data(200, "text/csv; charset=utf-8", []byte(body))
}
