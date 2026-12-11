ALTER TABLE sales ADD COLUMN credit_amount integer DEFAULT 0 NOT NULL;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN due_amount integer DEFAULT 0 NOT NULL;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN due_at integer;
--> statement-breakpoint
ALTER TABLE sales ADD COLUMN delivery_address text;
--> statement-breakpoint
ALTER TABLE sale_returns ADD COLUMN due_reduced integer DEFAULT 0 NOT NULL;
--> statement-breakpoint
ALTER TABLE customers ADD COLUMN address text;
--> statement-breakpoint
CREATE TABLE receivable_payments (
	id text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL,
	sale_id text NOT NULL,
	customer_id text,
	user_id text NOT NULL,
	amount integer NOT NULL,
	method text DEFAULT 'CASH' NOT NULL,
	note text,
	created_at integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (sale_id) REFERENCES sales(id) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE INDEX receivable_payments_sale_idx ON receivable_payments (sale_id);
--> statement-breakpoint
CREATE INDEX receivable_payments_tenant_idx ON receivable_payments (tenant_id, created_at);
--> statement-breakpoint
CREATE INDEX sales_due_idx ON sales (tenant_id, customer_id) WHERE due_amount > 0;
