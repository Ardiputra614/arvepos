ALTER TABLE `tenants` ADD `trial_ends_at` integer;--> statement-breakpoint
ALTER TABLE `tenants` ADD `trial_notice_level` integer DEFAULT 0 NOT NULL;--> statement-breakpoint
CREATE INDEX `tenants_trial_idx` ON `tenants` (`trial_ends_at`);--> statement-breakpoint
CREATE TABLE `tenant_deletions` (
	`id` text PRIMARY KEY NOT NULL,
	`tenant_name` text NOT NULL,
	`owner_email` text,
	`branch_count` integer DEFAULT 0 NOT NULL,
	`reason` text NOT NULL,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL
);
--> statement-breakpoint
-- Paket Gratis dihapus: usaha induk yang belum berlangganan Pro mendapat trial 7 hari mulai sekarang.
UPDATE `tenants` SET `trial_ends_at` = unixepoch() + 7 * 86400
WHERE `parent_tenant_id` IS NULL AND `plan` != 'pro' AND `slug` != 'platform' AND `trial_ends_at` IS NULL;
