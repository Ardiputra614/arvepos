-- Kunci unik pembelian dan pembayaran hutang dari HP (offline) supaya kiriman ulang tidak tercatat dua kali. Setara SQLite 0034_offline_purchases.
ALTER TABLE "purchases" ADD COLUMN "client_ref" TEXT;
ALTER TABLE "payable_payments" ADD COLUMN "client_ref" TEXT;
CREATE UNIQUE INDEX "purchases_ref_idx" ON "purchases" ("tenant_id", "client_ref") WHERE "client_ref" IS NOT NULL;
CREATE UNIQUE INDEX "payable_payments_ref_idx" ON "payable_payments" ("tenant_id", "client_ref") WHERE "client_ref" IS NOT NULL;
