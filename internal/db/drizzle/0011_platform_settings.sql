CREATE TABLE `platform_settings` (
	`key` text PRIMARY KEY NOT NULL,
	`value` text NOT NULL,
	`updated_at` integer NOT NULL
);
--> statement-breakpoint
ALTER TABLE `sales` ADD `payment_bank` text;--> statement-breakpoint
ALTER TABLE `sales` ADD `payment_ref` text;
