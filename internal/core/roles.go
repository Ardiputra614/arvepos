// Package core berisi aturan bisnis bersama: peran & izin, paket, status langganan, fitur, dan pengguna.
// Setiap file di sini adalah padanan langsung modul lib/*.ts di versi Next.js (disebut di komentar file).
package core

// Padanan lib/roles.ts.

const (
	PermDashboardView   = "dashboard.view"
	PermPosUse          = "pos.use"
	PermSalesView       = "sales.view"
	PermSalesVoid       = "sales.void"
	PermProductsView    = "products.view"
	PermProductsManage  = "products.manage"
	PermStockManage     = "stock.manage"
	PermCustomersManage = "customers.manage"
	PermUsersManage     = "users.manage"
	PermSettingsManage  = "settings.manage"
	PermPlatformManage  = "platform.manage"
)

var Roles = []string{"SUPERADMIN", "OWNER", "ADMIN", "MANAGER", "CASHIER", "WAREHOUSE"}

var RoleLabel = map[string]string{
	"SUPERADMIN": "Super Admin",
	"OWNER":      "Owner",
	"ADMIN":      "Admin",
	"MANAGER":    "Manager",
	"CASHIER":    "Kasir",
	"WAREHOUSE":  "Gudang",
}

var RoleDesc = map[string]string{
	"SUPERADMIN": "Pengelola platform: melihat semua toko, mengatur paket langganan, menangguhkan toko",
	"OWNER":      "Akses penuh ke toko, termasuk pengaturan toko dan pengguna",
	"ADMIN":      "Kelola pengguna, produk, stok, laporan, dan pengaturan",
	"MANAGER":    "Laporan, produk, stok, void transaksi, dan kasir",
	"CASHIER":    "Transaksi kasir, riwayat penjualan, dan pelanggan",
	"WAREHOUSE":  "Kelola produk dan stok barang",
}

var tenantPermissions = []string{
	PermDashboardView, PermPosUse, PermSalesView, PermSalesVoid, PermProductsView,
	PermProductsManage, PermStockManage, PermCustomersManage, PermUsersManage, PermSettingsManage,
}

var matrix = map[string][]string{
	"SUPERADMIN": {PermPlatformManage},
	"OWNER":      tenantPermissions,
	"ADMIN":      tenantPermissions,
	"MANAGER": {PermDashboardView, PermPosUse, PermSalesView, PermSalesVoid, PermProductsView,
		PermProductsManage, PermStockManage, PermCustomersManage},
	"CASHIER":   {PermPosUse, PermSalesView, PermProductsView, PermCustomersManage},
	"WAREHOUSE": {PermProductsView, PermProductsManage, PermStockManage},
}

// Can: apakah peran punya izin tertentu.
func Can(role, permission string) bool {
	for _, p := range matrix[role] {
		if p == permission {
			return true
		}
	}
	return false
}

// HomeFor: halaman awal setelah login, sesuai peran.
func HomeFor(role string) string {
	switch {
	case Can(role, PermPlatformManage):
		return "/admin"
	case Can(role, PermDashboardView):
		return "/dashboard"
	case Can(role, PermPosUse):
		return "/pos"
	}
	return "/products"
}

// AssignableRoles: peran yang boleh dibuat oleh peran tertentu.
func AssignableRoles(role string) []string {
	switch role {
	case "OWNER":
		return []string{"ADMIN", "MANAGER", "CASHIER", "WAREHOUSE"}
	case "ADMIN":
		return []string{"MANAGER", "CASHIER", "WAREHOUSE"}
	}
	return nil
}

// UserCan: izin akun ini, termasuk izin tambahan dari pengaturan usaha
// (kasir boleh atur stok bila Owner menyalakan "Kasir boleh atur stok").
func UserCan(u *CurrentUser, permission string) bool {
	if u == nil {
		return false
	}
	if Can(u.Role, permission) {
		return true
	}
	return permission == PermStockManage && u.Role == "CASHIER" && u.Features != nil && u.Features.CashierStock
}
