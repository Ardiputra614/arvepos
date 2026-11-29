ALTER TABLE sales ADD COLUMN cogs INTEGER NOT NULL DEFAULT 0;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN gross_profit INTEGER NOT NULL DEFAULT 0;
--> statement-breakpoint
ALTER TABLE sale_items ADD COLUMN cogs INTEGER NOT NULL DEFAULT 0;
--> statement-breakpoint
CREATE TABLE suppliers (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  phone TEXT,
  address TEXT,
  active INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE INDEX suppliers_tenant_idx ON suppliers(tenant_id);
--> statement-breakpoint
ALTER TABLE material_purchases ADD COLUMN supplier_id TEXT REFERENCES suppliers(id) ON DELETE SET NULL;
--> statement-breakpoint
CREATE TABLE expenses (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id),
  category TEXT NOT NULL,
  amount INTEGER NOT NULL,
  note TEXT,
  expense_at INTEGER NOT NULL DEFAULT (unixepoch()),
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE INDEX expenses_tenant_date ON expenses(tenant_id, expense_at);
--> statement-breakpoint
CREATE TABLE point_transactions (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  customer_id TEXT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
  sale_id TEXT REFERENCES sales(id) ON DELETE SET NULL,
  user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
  type TEXT NOT NULL,
  points INTEGER NOT NULL,
  note TEXT,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE INDEX points_customer_created ON point_transactions(customer_id, created_at);
--> statement-breakpoint
CREATE TABLE material_waste (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  material_id TEXT NOT NULL REFERENCES materials(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id),
  qty REAL NOT NULL,
  unit_cost REAL NOT NULL DEFAULT 0,
  reason TEXT,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE INDEX material_waste_tenant_created ON material_waste(tenant_id, created_at);
--> statement-breakpoint
CREATE TABLE cashier_shifts (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id),
  opened_at INTEGER NOT NULL DEFAULT (unixepoch()),
  closed_at INTEGER,
  opening_cash INTEGER NOT NULL DEFAULT 0,
  closing_cash INTEGER,
  expected_cash INTEGER,
  difference INTEGER,
  note TEXT
);
--> statement-breakpoint
CREATE INDEX shifts_tenant_opened ON cashier_shifts(tenant_id, opened_at);
--> statement-breakpoint
CREATE TABLE sale_returns (
  id TEXT PRIMARY KEY NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  sale_id TEXT NOT NULL REFERENCES sales(id),
  user_id TEXT NOT NULL REFERENCES users(id),
  amount INTEGER NOT NULL,
  reason TEXT,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
--> statement-breakpoint
CREATE INDEX returns_tenant_created ON sale_returns(tenant_id, created_at);
--> statement-breakpoint
CREATE TABLE sale_return_items (
  id TEXT PRIMARY KEY NOT NULL,
  return_id TEXT NOT NULL REFERENCES sale_returns(id) ON DELETE CASCADE,
  sale_item_id TEXT NOT NULL REFERENCES sale_items(id),
  qty REAL NOT NULL,
  amount INTEGER NOT NULL,
  cogs INTEGER NOT NULL DEFAULT 0
);
--> statement-breakpoint
CREATE INDEX return_items_return_idx ON sale_return_items(return_id);
