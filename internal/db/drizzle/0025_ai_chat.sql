CREATE TABLE `ai_messages` (
	`id` text PRIMARY KEY NOT NULL,
	`scope` text NOT NULL,
	`tenant_id` text,
	`user_id` text,
	`visitor_id` text,
	`role` text NOT NULL,
	`content` text DEFAULT '' NOT NULL,
	`created_at` integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (`tenant_id`) REFERENCES `tenants`(`id`) ON UPDATE no action ON DELETE cascade,
	FOREIGN KEY (`user_id`) REFERENCES `users`(`id`) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE INDEX `ai_messages_user_idx` ON `ai_messages` (`user_id`,`created_at`);--> statement-breakpoint
CREATE INDEX `ai_messages_visitor_idx` ON `ai_messages` (`visitor_id`,`created_at`);