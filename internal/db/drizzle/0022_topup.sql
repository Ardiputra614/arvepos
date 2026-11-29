ALTER TABLE `tenants` ADD `deposit_balance` integer DEFAULT 0 NOT NULL;
--> statement-breakpoint
ALTER TABLE `tenants` ADD `topup_settings` text;
--> statement-breakpoint
CREATE TABLE `deposit_ledger` (
	`id` text PRIMARY KEY NOT NULL,
	`tenant_id` text NOT NULL,
	`kind` text NOT NULL,
	`amount` integer NOT NULL,
	`balance_after` integer NOT NULL,
	`ref_id` text,
	`note` text,
	`user_id` text,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (`tenant_id`) REFERENCES `tenants`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE set null
);
--> statement-breakpoint
CREATE INDEX `deposit_ledger_tenant_created` ON `deposit_ledger` (`tenant_id`,`created_at`);
--> statement-breakpoint
CREATE TABLE `deposit_topups` (
	`id` text PRIMARY KEY NOT NULL,
	`tenant_id` text NOT NULL,
	`amount` integer NOT NULL,
	`status` text DEFAULT 'PENDING' NOT NULL,
	`session_id` text,
	`trx_id` text,
	`payment_url` text,
	`created_by` text,
	`paid_at` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (`tenant_id`) REFERENCES `tenants`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`created_by`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE set null
);
--> statement-breakpoint
CREATE INDEX `deposit_topups_tenant_created` ON `deposit_topups` (`tenant_id`,`created_at`);
--> statement-breakpoint
CREATE INDEX `deposit_topups_status` ON `deposit_topups` (`status`);
--> statement-breakpoint
CREATE TABLE `deposit_withdrawals` (
	`id` text PRIMARY KEY NOT NULL,
	`tenant_id` text NOT NULL,
	`amount` integer NOT NULL,
	`fee` integer DEFAULT 0 NOT NULL,
	`bank_name` text NOT NULL,
	`account_no` text NOT NULL,
	`account_name` text NOT NULL,
	`status` text DEFAULT 'REQUESTED' NOT NULL,
	`note` text,
	`admin_note` text,
	`requested_by` text,
	`processed_by` text,
	`processed_at` integer,
	`reminded_at` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (`tenant_id`) REFERENCES `tenants`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`requested_by`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE set null,
	FOREIGN KEY (`processed_by`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE set null
);
--> statement-breakpoint
CREATE INDEX `deposit_withdrawals_status` ON `deposit_withdrawals` (`status`,`created_at`);
--> statement-breakpoint
CREATE INDEX `deposit_withdrawals_tenant` ON `deposit_withdrawals` (`tenant_id`,`created_at`);
--> statement-breakpoint
CREATE TABLE `topup_orders` (
	`id` text PRIMARY KEY NOT NULL,
	`tenant_id` text NOT NULL,
	`company_id` text NOT NULL,
	`cashier_id` text,
	`sale_id` text,
	`ref` text NOT NULL,
	`sku` text NOT NULL,
	`product_name` text NOT NULL,
	`service_name` text,
	`customer_no` text NOT NULL,
	`cost` integer NOT NULL,
	`price` integer NOT NULL,
	`profit` integer NOT NULL,
	`base_cost` integer DEFAULT 0 NOT NULL,
	`status` text DEFAULT 'PENDING' NOT NULL,
	`sn` text,
	`message` text,
	`provider_order_id` text,
	`refunded_at` integer,
	`checked_at` integer,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	`updated_at` integer,
	FOREIGN KEY (`tenant_id`) REFERENCES `tenants`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`company_id`) REFERENCES `tenants`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`cashier_id`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE set null,
	FOREIGN KEY (`sale_id`) REFERENCES `sales`(`id`) ON UPDATE no action ON DELETE set null
);
--> statement-breakpoint
CREATE UNIQUE INDEX `topup_orders_ref` ON `topup_orders` (`ref`);
--> statement-breakpoint
CREATE INDEX `topup_orders_tenant_created` ON `topup_orders` (`tenant_id`,`created_at`);
--> statement-breakpoint
CREATE INDEX `topup_orders_company_created` ON `topup_orders` (`company_id`,`created_at`);
--> statement-breakpoint
CREATE INDEX `topup_orders_status` ON `topup_orders` (`status`);
