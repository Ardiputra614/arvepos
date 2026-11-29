ALTER TABLE products ADD COLUMN barcode TEXT;
--> statement-breakpoint
ALTER TABLE products ADD COLUMN description TEXT;
--> statement-breakpoint
ALTER TABLE products ADD COLUMN product_type TEXT NOT NULL DEFAULT 'PRODUCT';
--> statement-breakpoint
ALTER TABLE products ADD COLUMN unit TEXT NOT NULL DEFAULT 'pcs';
--> statement-breakpoint
ALTER TABLE sale_items ADD COLUMN custom_description TEXT;
--> statement-breakpoint
ALTER TABLE sale_items ADD COLUMN is_custom INTEGER NOT NULL DEFAULT 0;
--> statement-breakpoint
CREATE TABLE units (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  symbol TEXT NOT NULL,
  conversion_ratio REAL NOT NULL DEFAULT 1
);
--> statement-breakpoint
CREATE UNIQUE INDEX units_tenant_symbol ON units(tenant_id, symbol);
--> statement-breakpoint
CREATE TABLE product_units (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  product_id TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  unit_id TEXT NOT NULL REFERENCES units(id) ON DELETE CASCADE,
  conversion_ratio REAL NOT NULL DEFAULT 1,
  sell_price INTEGER NOT NULL DEFAULT 0,
  is_base INTEGER NOT NULL DEFAULT 0
);
--> statement-breakpoint
CREATE UNIQUE INDEX product_units_unique ON product_units(product_id, unit_id);
--> statement-breakpoint
CREATE TABLE notifications (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  sender_id TEXT REFERENCES users(id) ON DELETE SET NULL,
  title TEXT NOT NULL,
  message TEXT NOT NULL,
  read_at INTEGER,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE INDEX notifications_tenant_created ON notifications(tenant_id, created_at);
--> statement-breakpoint
CREATE TABLE materials (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  barcode TEXT,
  sku TEXT NOT NULL,
  name TEXT NOT NULL,
  unit TEXT NOT NULL DEFAULT 'pcs',
  purchase_cost REAL NOT NULL DEFAULT 0,
  stock REAL NOT NULL DEFAULT 0,
  min_stock REAL NOT NULL DEFAULT 0,
  active INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE UNIQUE INDEX materials_tenant_sku ON materials(tenant_id, sku);
--> statement-breakpoint
CREATE INDEX materials_tenant_idx ON materials(tenant_id);
--> statement-breakpoint
CREATE TABLE material_purchases (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  material_id TEXT NOT NULL REFERENCES materials(id) ON DELETE CASCADE,
  qty REAL NOT NULL,
  unit_cost REAL NOT NULL,
  total_cost REAL NOT NULL,
  supplier TEXT,
  note TEXT,
  purchased_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE INDEX material_purchases_tenant_date ON material_purchases(tenant_id, purchased_at);
--> statement-breakpoint
CREATE TABLE material_movements (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  material_id TEXT NOT NULL REFERENCES materials(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id),
  type TEXT NOT NULL,
  qty REAL NOT NULL,
  unit_cost REAL NOT NULL DEFAULT 0,
  note TEXT,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE INDEX material_movements_tenant_created ON material_movements(tenant_id, created_at);
--> statement-breakpoint
CREATE TABLE recipes (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  product_id TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  material_id TEXT NOT NULL REFERENCES materials(id) ON DELETE CASCADE,
  qty_per_unit REAL NOT NULL,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE UNIQUE INDEX recipes_product_material ON recipes(product_id, material_id);
--> statement-breakpoint
CREATE TABLE productions (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  product_id TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id),
  qty INTEGER NOT NULL,
  total_cost REAL NOT NULL DEFAULT 0,
  note TEXT,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE INDEX productions_tenant_created ON productions(tenant_id, created_at);
--> statement-breakpoint
-- Rebuild sale_items so custom services can have a NULL product_id and decimal quantities.
CREATE TABLE sale_items_new (
  id TEXT PRIMARY KEY NOT NULL,
  sale_id TEXT NOT NULL REFERENCES sales(id) ON DELETE CASCADE,
  product_id TEXT REFERENCES products(id),
  name TEXT NOT NULL,
  price INTEGER NOT NULL,
  cost INTEGER NOT NULL DEFAULT 0,
  qty REAL NOT NULL,
  subtotal INTEGER NOT NULL,
  custom_description TEXT,
  is_custom INTEGER NOT NULL DEFAULT 0
);
--> statement-breakpoint
INSERT INTO sale_items_new (id,sale_id,product_id,name,price,cost,qty,subtotal,custom_description,is_custom)
SELECT id,sale_id,product_id,name,price,cost,qty,subtotal,custom_description,is_custom FROM sale_items;
--> statement-breakpoint
DROP TABLE sale_items;
--> statement-breakpoint
ALTER TABLE sale_items_new RENAME TO sale_items;
--> statement-breakpoint
CREATE INDEX sale_items_sale_idx ON sale_items(sale_id);
