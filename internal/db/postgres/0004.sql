-- Kunci unik pembayaran piutang dari HP (offline) supaya kiriman ulang tidak tercatat dua kali. Setara SQLite 0033_offline_refs.
ALTER TABLE "receivable_payments" ADD COLUMN "client_ref" TEXT;
CREATE UNIQUE INDEX "receivable_payments_ref_idx" ON "receivable_payments" ("tenant_id", "client_ref") WHERE "client_ref" IS NOT NULL;
