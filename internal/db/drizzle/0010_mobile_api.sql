ALTER TABLE `api_tokens` ADD `kind` text DEFAULT 'INTEGRATION' NOT NULL;--> statement-breakpoint
ALTER TABLE `api_tokens` ADD `device_name` text;--> statement-breakpoint
ALTER TABLE `api_tokens` ADD `password_version` text;--> statement-breakpoint
ALTER TABLE `sales` ADD `client_ref` text;--> statement-breakpoint
CREATE UNIQUE INDEX `sales_tenant_client_ref` ON `sales` (`tenant_id`,`client_ref`);
