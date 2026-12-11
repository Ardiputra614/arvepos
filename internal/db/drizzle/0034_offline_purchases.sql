ALTER TABLE purchases ADD COLUMN client_ref text;
--> statement-breakpoint
ALTER TABLE payable_payments ADD COLUMN client_ref text;
--> statement-breakpoint
CREATE UNIQUE INDEX purchases_ref_idx ON purchases (tenant_id, client_ref) WHERE client_ref IS NOT NULL;
--> statement-breakpoint
CREATE UNIQUE INDEX payable_payments_ref_idx ON payable_payments (tenant_id, client_ref) WHERE client_ref IS NOT NULL;
