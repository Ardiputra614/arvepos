ALTER TABLE `products` ADD `parent_id` text;--> statement-breakpoint
ALTER TABLE `products` ADD `variant_label` text;--> statement-breakpoint
ALTER TABLE `products` ADD `variant_options` text;--> statement-breakpoint
ALTER TABLE `products` ADD `has_variants` integer DEFAULT false NOT NULL;--> statement-breakpoint
CREATE INDEX `products_parent_idx` ON `products` (`parent_id`);--> statement-breakpoint
ALTER TABLE `sale_items` ADD `options` text;--> statement-breakpoint
ALTER TABLE `sale_items` ADD `option_data` text;--> statement-breakpoint
CREATE TABLE `option_groups` (
	`id` text PRIMARY KEY NOT NULL,
	`tenant_id` text NOT NULL,
	`name` text NOT NULL,
	`min_select` integer DEFAULT 0 NOT NULL,
	`max_select` integer DEFAULT 1 NOT NULL,
	`active` integer DEFAULT true NOT NULL,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (`tenant_id`) REFERENCES `tenants`(`id`) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE INDEX `option_groups_tenant_idx` ON `option_groups` (`tenant_id`);--> statement-breakpoint
CREATE TABLE `option_items` (
	`id` text PRIMARY KEY NOT NULL,
	`group_id` text NOT NULL,
	`name` text NOT NULL,
	`price` integer DEFAULT 0 NOT NULL,
	`sort` integer DEFAULT 0 NOT NULL,
	`active` integer DEFAULT true NOT NULL,
	FOREIGN KEY (`group_id`) REFERENCES `option_groups`(`id`) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE INDEX `option_items_group_idx` ON `option_items` (`group_id`);--> statement-breakpoint
CREATE TABLE `product_option_groups` (
	`product_id` text NOT NULL,
	`group_id` text NOT NULL,
	`sort` integer DEFAULT 0 NOT NULL,
	FOREIGN KEY (`product_id`) REFERENCES `products`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`group_id`) REFERENCES `option_groups`(`id`) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE UNIQUE INDEX `product_option_groups_pk` ON `product_option_groups` (`product_id`,`group_id`);--> statement-breakpoint
CREATE INDEX `product_option_groups_group_idx` ON `product_option_groups` (`group_id`);
