package core

import (
	"sync"
	"time"
)

// Data tambahan layar kasir: tab Terlaris dan isian khusus jenis usaha.

const (
	topDays  = 30
	topLimit = 24
	topTTL   = 10 * time.Minute
)

// topCache: hanya urutan ID produk untuk tab Terlaris, bukan stok atau harga, jadi boleh terlambat beberapa menit.
// Tanpa ini setiap kali kasir dibuka seluruh penjualan 30 hari dihitung ulang.
type topCache struct {
	mu sync.Mutex
	m  map[string]topEntry
}

type topEntry struct {
	ids []string
	at  time.Time
}

// OftenSold: ID produk (induk untuk varian) yang paling sering masuk transaksi 30 hari terakhir. Diurutkan menurut
// jumlah transaksi, bukan jumlah barang, supaya satu pembelian borongan tidak menggeser barang yang dicari tiap hari.
func (s *Store) OftenSold(tenantID string, now time.Time) []string {
	if c := s.tops; c != nil {
		c.mu.Lock()
		e, ok := c.m[tenantID]
		c.mu.Unlock()
		if ok && time.Since(e.at) < topTTL {
			return e.ids
		}
	}
	ids := []string{}
	rows, err := s.DB.Query(`SELECT coalesce(p.parent_id, p.id), count(*) FROM sales JOIN sale_items i ON i.sale_id = sales.id
		JOIN products p ON p.id = i.product_id
		WHERE sales.tenant_id = ? AND sales.created_at >= ? AND sales.status = 'PAID' AND p.active = 1
		GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT `+itoa(topLimit), tenantID, now.AddDate(0, 0, -topDays).Unix())
	if err != nil {
		return ids
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int64
		if rows.Scan(&id, &n) == nil {
			ids = append(ids, id)
		}
	}
	// Toko baru: jangan disimpan dulu supaya penjualan pertama langsung terlihat.
	if c := s.tops; c != nil && rows.Err() == nil && len(ids) >= 6 {
		c.mu.Lock()
		if len(c.m) > 2000 { // batas memori; toko yang aktif terisi lagi sendiri
			clear(c.m)
		}
		c.m[tenantID] = topEntry{ids, time.Now()}
		c.mu.Unlock()
	}
	return ids
}

type PosTicket struct {
	ID           string  `json:"id"`
	Label        string  `json:"label"`
	CustomerName *string `json:"customerName"`
	CustomerID   *string `json:"customerId"`
	VehiclePlate *string `json:"vehiclePlate"`
	Staff        *string `json:"staff"`
}

type PosExtra struct {
	Expiry  map[string]string // apotek: produk → kedaluwarsa terdekat "MM/YY"
	Staff   []string          // bengkel dan salon: daftar petugas dari pengaturan antrean
	Tickets []PosTicket       // salon: nomor antrean hari ini yang belum dibayar
	Drivers []string          // toko yang mengantar barang: sopir yang sering dipakai
}

// PosExtras: hanya membaca yang dipakai jenis usaha itu, jadi toko lain tidak menunggu query tambahan.
func (s *Store) PosExtras(u *CurrentUser, now time.Time) PosExtra {
	x := PosExtra{Expiry: map[string]string{}, Staff: []string{}, Tickets: []PosTicket{}}
	switch u.BusinessType {
	case "APOTEK":
		rows, err := s.DB.Query(`SELECT product_id, min(expires_at) FROM product_batches
			WHERE tenant_id = ? AND qty > 0 AND expires_at IS NOT NULL GROUP BY product_id`, u.TenantID)
		if err != nil {
			return x
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var at int64
			if rows.Scan(&id, &at) == nil {
				x.Expiry[id] = time.Unix(at, 0).In(WIB).Format("01/06")
			}
		}
	case "GROSIR", "RETAIL", "UMUM":
		x.Drivers = s.Drivers(u.TenantID, now)
	case "BENGKEL", "SALON":
		t, err := s.Tenant(u.TenantID)
		if err != nil || t == nil {
			return x
		}
		x.Staff = ParseQueueSettings(t.QueueSettings, t.BusinessType).Staff
		if u.BusinessType != "SALON" {
			return x
		}
		rows, err := s.DB.Query(`SELECT `+ticketCols+` FROM queue_tickets WHERE tenant_id = ? AND day = ? AND sale_id IS NULL
			AND status IN ('MENUNGGU', 'DIPANGGIL', 'DIPROSES') ORDER BY created_at LIMIT 100`, u.TenantID, DayKey(now))
		if err != nil {
			return x
		}
		defer rows.Close()
		for rows.Next() {
			if t, err := ScanTicket(rows); err == nil {
				x.Tickets = append(x.Tickets, PosTicket{t.ID, TicketLabel(t.Prefix, t.Number), t.CustomerName, t.CustomerID, t.VehiclePlate, t.Staff})
			}
		}
	}
	return x
}
