ALTER TABLE products ADD COLUMN member_price INTEGER NOT NULL DEFAULT 0;
--> statement-breakpoint
ALTER TABLE products ADD COLUMN wholesale_price INTEGER NOT NULL DEFAULT 0;
--> statement-breakpoint
ALTER TABLE products ADD COLUMN decimal_stock INTEGER NOT NULL DEFAULT 0;
--> statement-breakpoint
ALTER TABLE customers ADD COLUMN customer_type TEXT NOT NULL DEFAULT 'GENERAL';
--> statement-breakpoint
ALTER TABLE customers ADD COLUMN points INTEGER NOT NULL DEFAULT 0;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN points_earned INTEGER NOT NULL DEFAULT 0;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN points_redeemed INTEGER NOT NULL DEFAULT 0;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN customer_type TEXT NOT NULL DEFAULT 'GENERAL';
--> statement-breakpoint
CREATE TABLE stock_opnames (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id),
  product_id TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  system_stock REAL NOT NULL,
  actual_stock REAL NOT NULL,
  difference REAL NOT NULL,
  note TEXT,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE INDEX stock_opnames_tenant_created ON stock_opnames(tenant_id, created_at);
--> statement-breakpoint
CREATE TABLE categories_meta (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  category_id TEXT NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
  description TEXT,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE UNIQUE INDEX categories_meta_unique ON categories_meta(category_id);
--> statement-breakpoint
-- stock_movements.qty must support decimal quantities; rebuild SQLite table.
CREATE TABLE stock_movements_new (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  product_id TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id),
  type TEXT NOT NULL,
  qty REAL NOT NULL,
  note TEXT,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
INSERT INTO stock_movements_new (id,tenant_id,product_id,user_id,type,qty,note,created_at) SELECT id,tenant_id,product_id,user_id,type,qty,note,created_at FROM stock_movements;
--> statement-breakpoint
DROP TABLE stock_movements;
--> statement-breakpoint
ALTER TABLE stock_movements_new RENAME TO stock_movements;
--> statement-breakpoint
CREATE INDEX stock_tenant_created ON stock_movements(tenant_id, created_at);
