package db

import (
	"path/filepath"
	"testing"
)

// Database dari varian 1.5.24 lain (tabel sell_units) dipindahkan ke product_packagings saat migrasi 0030.
func TestMigrateConvertsSellUnits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pos.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		// Kembali ke keadaan sebelum 0030: migrasi sesudahnya (0041, 0040, 0039, 0038, 0037, 0036, 0035, 0034, 0033, 0032, 0031) ikut dilepas.
		`DROP TABLE delivery_items`, `DROP TABLE deliveries`, `ALTER TABLE sales DROP COLUMN delivery_fee`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`ALTER TABLE sales DROP COLUMN order_source`, `ALTER TABLE sales DROP COLUMN table_no`, `ALTER TABLE sales DROP COLUMN order_name`,
		`ALTER TABLE sales DROP COLUMN note`, `ALTER TABLE sales DROP COLUMN ready_at`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`DROP TABLE play_subscriptions`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`DROP TABLE login_attempts`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`ALTER TABLE payments DROP COLUMN gateway`, `ALTER TABLE payments DROP COLUMN pay_meta`,
		`ALTER TABLE deposit_topups DROP COLUMN gateway`, `ALTER TABLE deposit_topups DROP COLUMN pay_meta`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`DROP TABLE sale_promos`, `DROP TABLE promos`, `ALTER TABLE tenants DROP COLUMN pos_settings`,
		`ALTER TABLE users DROP COLUMN pin_hash`, `ALTER TABLE users DROP COLUMN pin_failed`, `ALTER TABLE users DROP COLUMN pin_locked_until`,
		`ALTER TABLE sales DROP COLUMN promo_discount`, `ALTER TABLE sales DROP COLUMN rounding`, `ALTER TABLE sales DROP COLUMN approved_by`,
		`ALTER TABLE sale_items DROP COLUMN promo_id`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`DROP TABLE beta_testers`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`DROP INDEX purchases_ref_idx`, `DROP INDEX payable_payments_ref_idx`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`DROP INDEX receivable_payments_ref_idx`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`DROP TABLE sale_batches`, `DROP TABLE product_batches`, `DROP TABLE payable_payments`, `DROP TABLE purchase_items`, `DROP TABLE purchases`,
		`ALTER TABLE products DROP COLUMN drug_class`, `ALTER TABLE sales DROP COLUMN rx_number`, `ALTER TABLE sales DROP COLUMN rx_doctor`,
		`ALTER TABLE sales DROP COLUMN rx_patient`, `ALTER TABLE suppliers DROP COLUMN note`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`DROP INDEX sales_due_idx`,
		`DROP TABLE receivable_payments`,
		`ALTER TABLE sales DROP COLUMN credit_amount`,
		`ALTER TABLE sales DROP COLUMN due_amount`,
		`ALTER TABLE sales DROP COLUMN due_at`,
		`ALTER TABLE sales DROP COLUMN delivery_address`,
		`ALTER TABLE sale_returns DROP COLUMN due_reduced`,
		`ALTER TABLE customers DROP COLUMN address`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
		`DROP TABLE product_packagings`,
		`DROP INDEX stock_movements_client_ref`,
		`ALTER TABLE stock_movements DROP COLUMN client_ref`,
		`CREATE TABLE sell_units (id text PRIMARY KEY NOT NULL, tenant_id text NOT NULL, product_id text NOT NULL, name text NOT NULL,
			factor real NOT NULL, price integer DEFAULT 0 NOT NULL, member_price integer DEFAULT 0 NOT NULL,
			wholesale_price integer DEFAULT 0 NOT NULL, barcode text, sort integer DEFAULT 0 NOT NULL)`,
		`INSERT INTO tenants (id, name, slug) VALUES ('t', 'Toko', 'toko')`,
		`INSERT INTO products (id, tenant_id, sku, name, price, member_price, wholesale_price, cost, stock, min_stock, unit)
			VALUES ('p', 't', 'AIR', 'Air', 4000, 3000, 0, 2800, 100, 5, 'pcs')`,
		`INSERT INTO sell_units VALUES ('u-dus', 't', 'p', 'Dus', 24, 90000, 0, 85000, 'DUS-AIR', 1), ('u-pack', 't', 'p', 'Pack', 6, 0, 0, 0, NULL, 0)`,
		`DELETE FROM __drizzle_migrations WHERE created_at = (SELECT max(created_at) FROM __drizzle_migrations)`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := Migrate(d); err != nil {
		t.Fatal(err)
	}
	type row struct {
		name                         string
		factor                       int
		barcode                      string
		eff, effMember, effWholesale int64
		price                        *int64
	}
	got := map[string]row{}
	rows, err := d.Query(`SELECT id, name, factor, barcode, effective_price, effective_member_price, effective_wholesale_price, price FROM product_packagings`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		var r row
		if err := rows.Scan(&id, &r.name, &r.factor, &r.barcode, &r.eff, &r.effMember, &r.effWholesale, &r.price); err != nil {
			t.Fatal(err)
		}
		got[id] = r
	}
	rows.Close()
	dus, pack := got["u-dus"], got["u-pack"]
	if dus.factor != 24 || dus.barcode != "DUS-AIR" || dus.eff != 90000 || dus.effMember != 72000 || dus.effWholesale != 85000 || dus.price == nil || *dus.price != 90000 {
		t.Fatalf("Dus: %+v", dus)
	}
	// Harga kosong = otomatis; grosir produk 0 berarti ikut harga member.
	if pack.factor != 6 || pack.eff != 24000 || pack.effMember != 18000 || pack.effWholesale != 18000 || pack.price != nil {
		t.Fatalf("Pack: %+v", pack)
	}
	var n int
	if err := d.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'sell_units'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("sell_units masih ada: %v %d", err, n)
	}
	d.Close()
}
