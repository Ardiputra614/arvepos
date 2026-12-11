ALTER TABLE tenants ADD COLUMN pos_settings text;
--> statement-breakpoint
ALTER TABLE users ADD COLUMN pin_hash text;
--> statement-breakpoint
ALTER TABLE users ADD COLUMN pin_failed integer DEFAULT 0 NOT NULL;
--> statement-breakpoint
ALTER TABLE users ADD COLUMN pin_locked_until integer;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN promo_discount integer DEFAULT 0 NOT NULL;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN rounding integer DEFAULT 0 NOT NULL;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN approved_by text;
--> statement-breakpoint
ALTER TABLE sale_items ADD COLUMN promo_id text;
--> statement-breakpoint
CREATE TABLE promos (
	id text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL,
	name text NOT NULL,
	kind text NOT NULL,
	active integer DEFAULT 1 NOT NULL,
	start_date text,
	end_date text,
	days text,
	time_from text,
	time_to text,
	product_id text,
	get_product_id text,
	promo_price integer DEFAULT 0 NOT NULL,
	min_spend integer DEFAULT 0 NOT NULL,
	discount_type text DEFAULT 'AMOUNT' NOT NULL,
	discount_value integer DEFAULT 0 NOT NULL,
	max_discount integer DEFAULT 0 NOT NULL,
	buy_qty integer DEFAULT 0 NOT NULL,
	get_qty integer DEFAULT 0 NOT NULL,
	limit_per_sale integer DEFAULT 0 NOT NULL,
	deleted_at integer,
	created_at integer DEFAULT (unixepoch()) NOT NULL,
	updated_at integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE INDEX promos_tenant_idx ON promos (tenant_id);
--> statement-breakpoint
CREATE TABLE sale_promos (
	id text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL,
	sale_id text NOT NULL,
	promo_id text NOT NULL,
	name text NOT NULL,
	kind text NOT NULL,
	amount integer DEFAULT 0 NOT NULL,
	qty real DEFAULT 0 NOT NULL,
	created_at integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (sale_id) REFERENCES sales(id) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE INDEX sale_promos_sale_idx ON sale_promos (sale_id);
--> statement-breakpoint
CREATE INDEX sale_promos_tenant_idx ON sale_promos (tenant_id, created_at);
