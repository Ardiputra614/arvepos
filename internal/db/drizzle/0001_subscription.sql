ALTER TABLE `tenants` ADD `plan_expires_at` integer;--> statement-breakpoint
ALTER TABLE `tenants` ADD `status` text DEFAULT 'active' NOT NULL;