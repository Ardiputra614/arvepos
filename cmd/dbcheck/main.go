// dbcheck: buka database (menjalankan migrasi bila perlu) lalu cetak jumlah migrasi tercatat. Untuk uji kecocokan.
package main

import (
	"fmt"
	"os"

	"posgo/internal/db"
)

func main() {
	d, err := db.Open(os.Args[1])
	if err != nil {
		fmt.Println("GAGAL:", err)
		os.Exit(1)
	}
	var n int
	d.QueryRow(`SELECT count(*) FROM "__drizzle_migrations"`).Scan(&n)
	fmt.Println("migrasi tercatat:", n)
}
