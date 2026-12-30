ALTER TABLE sales ADD COLUMN delivery_fee integer DEFAULT 0 NOT NULL;
--> statement-breakpoint
CREATE TABLE deliveries (
	id text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL REFERENCES tenants(id) ON DELETE cascade,
	sale_id text NOT NULL REFERENCES sales(id) ON DELETE cascade,
	seq integer DEFAULT 1 NOT NULL,
	status text DEFAULT 'PENDING' NOT NULL,
	send_date text,
	driver text,
	recipient text,
	phone text,
	address text,
	note text,
	sent_at integer,
	delivered_at integer,
	created_at integer DEFAULT (unixepoch()) NOT NULL,
	updated_at integer DEFAULT (unixepoch()) NOT NULL
);
--> statement-breakpoint
CREATE INDEX deliveries_tenant_status_idx ON deliveries (tenant_id, status, send_date);
--> statement-breakpoint
CREATE UNIQUE INDEX deliveries_sale_seq_idx ON deliveries (sale_id, seq);
--> statement-breakpoint
CREATE TABLE delivery_items (
	delivery_id text NOT NULL REFERENCES deliveries(id) ON DELETE cascade,
	sale_item_id text NOT NULL REFERENCES sale_items(id) ON DELETE cascade,
	qty real NOT NULL,
	PRIMARY KEY (delivery_id, sale_item_id)
);
--> statement-breakpoint
CREATE INDEX delivery_items_sale_item_idx ON delivery_items (sale_item_id);
