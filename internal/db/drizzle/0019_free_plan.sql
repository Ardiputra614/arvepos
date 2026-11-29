ALTER TABLE `plans` ADD `max_sales_per_day` integer DEFAULT -1 NOT NULL;
--> statement-breakpoint
ALTER TABLE `plans` ADD `report_days` integer DEFAULT -1 NOT NULL;
--> statement-breakpoint
ALTER TABLE `plans` ADD `receipt_branding` integer DEFAULT false NOT NULL;
--> statement-breakpoint
ALTER TABLE `plans` ADD `is_free` integer DEFAULT false NOT NULL;
--> statement-breakpoint
ALTER TABLE `tenants` ADD `renew_notice_level` integer DEFAULT 0 NOT NULL;
--> statement-breakpoint
ALTER TABLE `tenants` ADD `renew_notice_for` integer;
--> statement-breakpoint
-- Paket Gratis: tujuan otomatis setelah trial atau langganan berakhir. Tidak bisa dibeli.
INSERT INTO `plans` (`code`,`name`,`tagline`,`price_monthly`,`yearly_discount`,`max_users`,`max_products`,`max_branches`,`f_price_tiers`,`f_variants`,`f_options`,`f_materials`,`f_queue`,`f_api`,`f_group_report`,`max_sales_per_day`,`report_days`,`receipt_branding`,`is_free`,`highlight`,`active`,`sort`) VALUES
	('gratis','Gratis','Warung kecil, mulai tanpa biaya',0,0,1,50,1,0,0,0,0,0,0,0,20,7,1,1,0,1,0);
--> statement-breakpoint
ALTER TABLE `tenants` ADD `last_login_at` integer;
