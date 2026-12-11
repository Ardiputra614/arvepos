ALTER TABLE receivable_payments ADD COLUMN client_ref text;
--> statement-breakpoint
CREATE UNIQUE INDEX receivable_payments_ref_idx ON receivable_payments (tenant_id, client_ref) WHERE client_ref IS NOT NULL;
