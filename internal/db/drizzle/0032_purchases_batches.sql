CREATE TABLE purchases (
	id text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL,
	supplier_id text,
	user_id text NOT NULL,
	number text NOT NULL,
	invoice_no text,
	total integer DEFAULT 0 NOT NULL,
	paid integer DEFAULT 0 NOT NULL,
	due_amount integer DEFAULT 0 NOT NULL,
	due_at integer,
	note text,
	status text DEFAULT 'POSTED' NOT NULL,
	created_at integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE TABLE purchase_items (
	id text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL,
	purchase_id text NOT NULL,
	product_id text NOT NULL,
	name text NOT NULL,
	qty real NOT NULL,
	unit_cost integer DEFAULT 0 NOT NULL,
	subtotal integer DEFAULT 0 NOT NULL,
	batch_id text,
	created_at integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE TABLE payable_payments (
	id text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL,
	purchase_id text NOT NULL,
	supplier_id text,
	user_id text NOT NULL,
	amount integer NOT NULL,
	method text DEFAULT 'CASH' NOT NULL,
	note text,
	created_at integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE TABLE product_batches (
	id text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL,
	product_id text NOT NULL,
	batch_no text DEFAULT '' NOT NULL,
	expires_at integer,
	qty real DEFAULT 0 NOT NULL,
	initial_qty real DEFAULT 0 NOT NULL,
	purchase_id text,
	created_at integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE TABLE sale_batches (
	id text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL,
	sale_id text NOT NULL,
	product_id text NOT NULL,
	batch_id text NOT NULL,
	qty real NOT NULL,
	created_at integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
ALTER TABLE products ADD COLUMN drug_class text;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN rx_number text;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN rx_doctor text;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN rx_patient text;
--> statement-breakpoint
ALTER TABLE suppliers ADD COLUMN note text;
--> statement-breakpoint
CREATE INDEX purchases_tenant_idx ON purchases (tenant_id, created_at);
--> statement-breakpoint
CREATE INDEX purchases_due_idx ON purchases (tenant_id, supplier_id) WHERE due_amount > 0;
--> statement-breakpoint
CREATE INDEX purchase_items_purchase_idx ON purchase_items (purchase_id);
--> statement-breakpoint
CREATE INDEX payable_payments_purchase_idx ON payable_payments (purchase_id);
--> statement-breakpoint
CREATE INDEX product_batches_product_idx ON product_batches (tenant_id, product_id, expires_at);
--> statement-breakpoint
CREATE INDEX product_batches_expiry_idx ON product_batches (tenant_id, expires_at) WHERE qty > 0;
--> statement-breakpoint
CREATE INDEX sale_batches_sale_idx ON sale_batches (sale_id);
