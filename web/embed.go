// Package web: hasil build React (web/dist) yang ditanam ke dalam binary Go.
// Jalankan `npm run build` di folder ini sebelum `go build`.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
