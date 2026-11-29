package core

import (
	"strconv"
)

// BusinessError: pesan untuk pengguna (padanan lib/errors.ts). Kesalahan lain dicatat di log dan diganti pesan umum.
type BusinessError string

func (e BusinessError) Error() string { return string(e) }

// JSNum: angka dicetak seperti JavaScript (5, 2.5, 0.1) untuk pesan yang sama persis dengan versi Next.js.
func JSNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
