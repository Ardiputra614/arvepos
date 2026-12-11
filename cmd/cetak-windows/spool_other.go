//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
)

// Di luar Windows program ini tidak dipakai (browser bisa mencetak USB langsung). Supaya proyek tetap bisa dibangun
// dan alurnya bisa diuji: bila ARVEPOS_CETAK_UJI berisi folder, tersedia satu printer "UJI" yang menulis ke file di sana.
type testSpooler struct{ dir string }

func newSpooler() spooler { return testSpooler{os.Getenv("ARVEPOS_CETAK_UJI")} }

func (t testSpooler) Printers() ([]string, string, error) {
	if t.dir == "" {
		return nil, "", nil
	}
	return []string{"UJI"}, "UJI", nil
}

func (t testSpooler) PrintRaw(_, title string, data []byte) error {
	if t.dir == "" {
		return errors.New("ARVEPoS Cetak hanya untuk Windows")
	}
	return os.WriteFile(filepath.Join(t.dir, filepath.Base(title)+".prn"), data, 0o600)
}
