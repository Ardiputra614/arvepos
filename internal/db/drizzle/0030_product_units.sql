CREATE TABLE product_packagings (
    id TEXT PRIMARY KEY NOT NULL,
    tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    factor INTEGER NOT NULL CHECK (factor BETWEEN 2 AND 1000000),
    barcode TEXT NOT NULL DEFAULT '',
    price INTEGER,
    member_price INTEGER,
    wholesale_price INTEGER,
    effective_price INTEGER NOT NULL,
    effective_member_price INTEGER NOT NULL,
    effective_wholesale_price INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    retired_at INTEGER
);
--> statement-breakpoint
CREATE INDEX product_packagings_product ON product_packagings(tenant_id, product_id, retired_at);
--> statement-breakpoint
CREATE UNIQUE INDEX product_packagings_barcode ON product_packagings(tenant_id, barcode) WHERE barcode <> '' AND retired_at IS NULL;
--> statement-breakpoint
ALTER TABLE sale_items ADD COLUMN unit_name TEXT;
--> statement-breakpoint
ALTER TABLE sale_items ADD COLUMN unit_factor INTEGER NOT NULL DEFAULT 1 CHECK (unit_factor >= 1);
--> statement-breakpoint
ALTER TABLE stock_movements ADD COLUMN client_ref TEXT;
--> statement-breakpoint
CREATE UNIQUE INDEX stock_movements_client_ref ON stock_movements(tenant_id, client_ref) WHERE client_ref IS NOT NULL;
