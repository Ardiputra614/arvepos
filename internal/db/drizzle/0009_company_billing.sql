ALTER TABLE `tenants` ADD `parent_tenant_id` text;--> statement-breakpoint
ALTER TABLE `tenants` ADD `branch_quota` integer DEFAULT 1 NOT NULL;--> statement-breakpoint
ALTER TABLE `payments` ADD `branches` integer DEFAULT 1 NOT NULL;--> statement-breakpoint
CREATE INDEX `tenants_parent_idx` ON `tenants` (`parent_tenant_id`);--> statement-breakpoint
-- Cabang yang sudah dibuat lewat keanggotaan Owner diikat ke toko asal Owner tersebut.
UPDATE `tenants` SET `parent_tenant_id` = (
  SELECT u.`tenant_id` FROM `memberships` m JOIN `users` u ON u.`id` = m.`user_id`
  WHERE m.`tenant_id` = `tenants`.`id` AND m.`role` = 'OWNER' ORDER BY m.`created_at` LIMIT 1
) WHERE `id` IN (SELECT `tenant_id` FROM `memberships` WHERE `role` = 'OWNER');
