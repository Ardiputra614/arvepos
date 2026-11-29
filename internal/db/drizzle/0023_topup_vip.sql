ALTER TABLE `topup_orders` ADD `kind` text DEFAULT 'prepaid' NOT NULL;
--> statement-breakpoint
ALTER TABLE `topup_orders` ADD `needs_review` integer DEFAULT false NOT NULL;
--> statement-breakpoint
CREATE INDEX `topup_orders_provider` ON `topup_orders` (`provider_order_id`);
--> statement-breakpoint
CREATE INDEX `topup_orders_sale` ON `topup_orders` (`sale_id`);
--> statement-breakpoint
CREATE TABLE `topup_products` (
	`sku` text PRIMARY KEY NOT NULL,
	`kind` text NOT NULL,
	`name` text NOT NULL,
	`brand` text NOT NULL,
	`category` text NOT NULL,
	`service_slug` text NOT NULL,
	`service_name` text NOT NULL,
	`base_price` integer NOT NULL,
	`available` integer DEFAULT true NOT NULL,
	`note` text,
	`cut_off` text,
	`down_until` integer,
	`down_reason` text,
	`removed` integer DEFAULT false NOT NULL,
	`synced_at` integer NOT NULL
);
--> statement-breakpoint
CREATE INDEX `topup_products_service` ON `topup_products` (`service_slug`);
