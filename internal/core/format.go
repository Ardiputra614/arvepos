package core

import (
	"strconv"
	"strings"
	"time"
)

// Padanan lib/format.ts: format tanggal & uang Indonesia (WIB), sama persis dengan Intl id-ID di versi Next.js.

var monthShort = []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
var monthLong = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

// FormatDate: "5 Jan 2026".
func FormatDate(t time.Time) string {
	w := t.In(WIB)
	return strconv.Itoa(w.Day()) + " " + monthShort[w.Month()-1] + " " + strconv.Itoa(w.Year())
}

// FormatDateLong: "5 Januari 2026".
func FormatDateLong(t time.Time) string {
	w := t.In(WIB)
	return strconv.Itoa(w.Day()) + " " + monthLong[w.Month()-1] + " " + strconv.Itoa(w.Year())
}

// FormatTime: "08.05".
func FormatTime(t time.Time) string { return t.In(WIB).Format("15.04") }

// FormatDateTime: "5 Jan 2026, 08.02".
func FormatDateTime(t time.Time) string { return FormatDate(t) + ", " + FormatTime(t) }

// thousands: 1234567 → "1.234.567".
func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	return b.String()
}

// FormatRupiah: "Rp 12.000" (spasi tak terputus, seperti Intl id-ID currency IDR).
func FormatRupiah(n float64) string {
	v := int64(JSRound(n))
	if v < 0 {
		return "-Rp " + thousands(-v)
	}
	return "Rp " + thousands(v)
}

// MonthLabel: "November 2026".
func MonthLabel(t time.Time) string {
	w := t.In(WIB)
	return monthLong[int(w.Month())-1] + " " + strconv.Itoa(w.Year())
}
