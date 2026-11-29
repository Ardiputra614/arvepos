package server

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

// Legacy media is read only and disabled unless LEGACY_MEDIA_DIR explicitly points
// to a directory containing image/ and video/. No production path is the default.
var legacyMediaName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,254}$`)

var legacyMediaTypes = map[string]map[string]string{
	"image": {".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".gif": "image/gif", ".avif": "image/avif"},
	"video": {".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime"},
}

func (s *Server) legacyMediaFile(c *gin.Context, folder, name string) {
	rootPath := strings.TrimSpace(os.Getenv("LEGACY_MEDIA_DIR"))
	typ := legacyMediaTypes[folder][strings.ToLower(filepath.Ext(name))]
	if rootPath == "" || !filepath.IsAbs(rootPath) || !legacyMediaName.MatchString(name) || name == ".." || typ == "" {
		c.String(http.StatusNotFound, "Tidak ditemukan")
		return
	}
	// OpenRoot confines symlink resolution to the configured root. It also
	// prevents a symlink in either the folder or filename escaping that root.
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		c.String(http.StatusNotFound, "Tidak ditemukan")
		return
	}
	defer root.Close()
	file, err := root.Open(folder + "/" + name)
	if err != nil {
		c.String(http.StatusNotFound, "Tidak ditemukan")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.String(http.StatusNotFound, "Tidak ditemukan")
		return
	}
	c.Header("Content-Type", typ)
	c.Header("Cache-Control", "public, max-age=3600")
	// ServeContent supports byte ranges for existing video links without loading
	// a potentially large video into memory.
	http.ServeContent(c.Writer, c.Request, name, info.ModTime(), file)
}
