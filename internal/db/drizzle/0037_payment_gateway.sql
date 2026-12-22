ALTER TABLE payments ADD COLUMN gateway text DEFAULT 'ipaymu' NOT NULL;
--> statement-breakpoint
ALTER TABLE payments ADD COLUMN pay_meta text;
--> statement-breakpoint
ALTER TABLE deposit_topups ADD COLUMN gateway text DEFAULT 'ipaymu' NOT NULL;
--> statement-breakpoint
ALTER TABLE deposit_topups ADD COLUMN pay_meta text;
