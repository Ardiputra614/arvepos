-- Produk yang dihapus pengguna: disembunyikan (deleted_at diisi, active = 0), riwayat penjualan tetap utuh.
ALTER TABLE `products` ADD `deleted_at` integer;--> statement-breakpoint
CREATE INDEX `products_tenant_deleted_idx` ON `products` (`tenant_id`,`deleted_at`);
