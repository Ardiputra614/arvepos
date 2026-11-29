ALTER TABLE `tenants` ADD `queue_settings` text;--> statement-breakpoint
ALTER TABLE `tenants` ADD `queue_key` text;--> statement-breakpoint
CREATE UNIQUE INDEX `tenants_queue_key_unique` ON `tenants` (`queue_key`);--> statement-breakpoint
CREATE TABLE `queue_tickets` (
	`id` text PRIMARY KEY NOT NULL,
	`tenant_id` text NOT NULL,
	`day` text NOT NULL,
	`number` integer NOT NULL,
	`prefix` text DEFAULT 'A' NOT NULL,
	`status` text DEFAULT 'MENUNGGU' NOT NULL,
	`source` text DEFAULT 'STAFF' NOT NULL,
	`customer_name` text,
	`phone` text,
	`note` text,
	`vehicle_plate` text,
	`staff` text,
	`counter` text,
	`sale_id` text,
	`customer_id` text,
	`public_token` text NOT NULL,
	`notified_ahead` integer DEFAULT false NOT NULL,
	`created_by` text,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	`called_at` integer,
	`started_at` integer,
	`ready_at` integer,
	`done_at` integer,
	FOREIGN KEY (`tenant_id`) REFERENCES `tenants`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`sale_id`) REFERENCES `sales`(`id`) ON UPDATE no action ON DELETE set null,
	FOREIGN KEY (`customer_id`) REFERENCES `customers`(`id`) ON UPDATE no action ON DELETE set null,
	FOREIGN KEY (`created_by`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE set null
);
--> statement-breakpoint
CREATE UNIQUE INDEX `queue_tickets_public_token_unique` ON `queue_tickets` (`public_token`);--> statement-breakpoint
CREATE UNIQUE INDEX `queue_tickets_tenant_day_number` ON `queue_tickets` (`tenant_id`,`day`,`number`);--> statement-breakpoint
CREATE INDEX `queue_tickets_tenant_day_status` ON `queue_tickets` (`tenant_id`,`day`,`status`);--> statement-breakpoint
CREATE INDEX `queue_tickets_sale_idx` ON `queue_tickets` (`sale_id`);
