package core

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Padanan lib/app-download.ts: unduhan APK Android dan tautan toko aplikasi.

func DownloadDir() string {
	if dir := strings.TrimSpace(os.Getenv("DOWNLOAD_DIR")); dir != "" {
		return dir
	}
	return filepath.Join(serverDataDir(), "downloads")
}

func externalApkURL() string {
	raw := strings.TrimSpace(os.Getenv("ANDROID_APK_URL"))
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return u.String()
}

type LocalApk struct {
	File  string
	Size  int64
	MTime time.Time
}

func LocalApkFile() *LocalApk {
	entries, err := os.ReadDir(DownloadDir())
	if err != nil {
		return nil
	}
	var list []LocalApk
	for _, e := range entries {
		if !strings.HasSuffix(strings.ToLower(e.Name()), ".apk") {
			continue
		}
		f := filepath.Join(DownloadDir(), e.Name())
		st, err := os.Stat(f)
		if err != nil || st.Size() == 0 || !st.Mode().IsRegular() {
			continue
		}
		list = append(list, LocalApk{f, st.Size(), st.ModTime()})
	}
	if len(list) == 0 {
		return nil
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].MTime.After(list[j].MTime) })
	return &list[0]
}

var (
	hashMu    sync.Mutex
	hashCache = map[string]string{}
	verRe     = regexp.MustCompile(`(\d+\.\d+\.\d+)`)
	shaRe     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func sha256Of(file string, mtime time.Time) any {
	key := file + ":" + mtime.String()
	hashMu.Lock()
	defer hashMu.Unlock()
	if h, ok := hashCache[key]; ok {
		return h
	}
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil
	}
	v := hex.EncodeToString(h.Sum(nil))
	hashCache[key] = v
	return v
}

func ApkVersion(file string) any {
	if v := strings.TrimSpace(os.Getenv("ANDROID_APK_VERSION")); v != "" {
		return cutN(v, 20)
	}
	if m := verRe.FindStringSubmatch(filepath.Base(file)); file != "" && m != nil {
		return m[1]
	}
	return nil
}

// AndroidDownload: info tombol unduh (nil bila belum ada APK).
func AndroidDownload() map[string]any {
	if externalApkURL() != "" {
		var sha any
		if v := strings.ToLower(strings.TrimSpace(os.Getenv("ANDROID_APK_SHA256"))); shaRe.MatchString(v) {
			sha = v
		}
		return map[string]any{"href": "/unduh/android", "source": "url", "version": ApkVersion(""), "sizeBytes": nil, "sha256": sha, "updatedAt": nil}
	}
	l := LocalApkFile()
	if l == nil {
		return nil
	}
	return map[string]any{"href": "/unduh/android", "source": "file", "version": ApkVersion(l.File), "sizeBytes": l.Size, "sha256": sha256Of(l.File, l.MTime), "updatedAt": JSTime(l.MTime)}
}

// AndroidTarget: url luar (https) atau file lokal.
func AndroidTarget() (string, *LocalApk) {
	if u := externalApkURL(); u != "" {
		return u, nil
	}
	return "", LocalApkFile()
}

func storeURL(raw string, hosts []string) any {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !contains(hosts, u.Hostname()) {
		return nil
	}
	return u.String()
}

func StoreLinks() map[string]any {
	return map[string]any{
		"play":     storeURL(os.Getenv("PLAY_STORE_URL"), []string{"play.google.com"}),
		"appStore": storeURL(os.Getenv("APP_STORE_URL"), []string{"apps.apple.com", "itunes.apple.com"}),
	}
}

func AppsAvailable() bool {
	s := StoreLinks()
	return s["play"] != nil || s["appStore"] != nil || AndroidDownload() != nil
}
