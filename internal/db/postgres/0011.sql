-- Catatan kasir: asal pesanan, meja, atas nama, catatan, dan perkiraan selesai. Setara SQLite 0040_pos_notes.
ALTER TABLE "sales" ADD COLUMN "order_source" TEXT;
ALTER TABLE "sales" ADD COLUMN "table_no" TEXT;
ALTER TABLE "sales" ADD COLUMN "order_name" TEXT;
ALTER TABLE "sales" ADD COLUMN "note" TEXT;
ALTER TABLE "sales" ADD COLUMN "ready_at" BIGINT;
