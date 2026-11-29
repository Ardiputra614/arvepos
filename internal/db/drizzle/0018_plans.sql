-- Paket langganan bertingkat (Basic, Pro, Bisnis). Harga, batas, dan fitur diatur Super Admin. Batas -1 = tanpa batas.
CREATE TABLE `plans` (
	`code` text PRIMARY KEY NOT NULL,
	`name` text NOT NULL,
	`tagline` text DEFAULT '' NOT NULL,
	`price_monthly` integer NOT NULL,
	`yearly_discount` integer DEFAULT 0 NOT NULL,
	`max_users` integer NOT NULL,
	`max_products` integer NOT NULL,
	`max_branches` integer NOT NULL,
	`f_price_tiers` integer DEFAULT true NOT NULL,
	`f_variants` integer DEFAULT true NOT NULL,
	`f_options` integer DEFAULT true NOT NULL,
	`f_materials` integer DEFAULT true NOT NULL,
	`f_queue` integer DEFAULT true NOT NULL,
	`f_api` integer DEFAULT true NOT NULL,
	`f_group_report` integer DEFAULT true NOT NULL,
	`highlight` integer DEFAULT false NOT NULL,
	`active` integer DEFAULT true NOT NULL,
	`sort` integer NOT NULL,
	`updated_at` integer DEFAULT (unixepoch()) NOT NULL
);
--> statement-breakpoint
INSERT INTO `plans` (`code`,`name`,`tagline`,`price_monthly`,`yearly_discount`,`max_users`,`max_products`,`max_branches`,`f_price_tiers`,`f_variants`,`f_options`,`f_materials`,`f_queue`,`f_api`,`f_group_report`,`highlight`,`active`,`sort`) VALUES
	('basic','Basic','Toko kecil, satu kasir',59000,17,2,300,1,0,0,0,0,0,0,0,0,1,1),
	('pro','Pro','Toko, kafe, laundry, bengkel',119000,17,10,-1,3,1,1,1,1,1,1,0,1,1,2),
	('bisnis','Bisnis','Banyak cabang dan tim besar',229000,17,-1,-1,10,1,1,1,1,1,1,1,0,1,3);
--> statement-breakpoint
ALTER TABLE `tenants` ADD `plan_code` text DEFAULT 'pro' NOT NULL;
--> statement-breakpoint
-- Pelanggan lama yang memakai lebih dari batas paket Pro (cabang atau pengguna) dipindah ke Bisnis supaya tidak terkunci.
UPDATE `tenants` SET `plan_code` = 'bisnis' WHERE `parent_tenant_id` IS NULL AND (`branch_quota` > 3 OR (SELECT count(*) FROM `users` u WHERE u.`tenant_id` = `tenants`.`id` AND u.`active` = 1) > 10);
--> statement-breakpoint
-- API /api/v1 khusus aplikasi HP: token integrasi buatan Pengaturan dicabut. Kolom f_api tidak dipakai lagi.
UPDATE `api_tokens` SET `revoked_at` = unixepoch() WHERE `kind` <> 'DEVICE' AND `revoked_at` IS NULL;
