ALTER TABLE `queue_tickets` ADD `service` text;
--> statement-breakpoint
DROP INDEX `queue_tickets_tenant_day_number`;
--> statement-breakpoint
CREATE UNIQUE INDEX `queue_tickets_tenant_day_prefix_number` ON `queue_tickets` (`tenant_id`,`day`,`prefix`,`number`);
