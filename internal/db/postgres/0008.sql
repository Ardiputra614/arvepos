ALTER TABLE "payments" ADD COLUMN "gateway" TEXT NOT NULL DEFAULT 'ipaymu';
ALTER TABLE "payments" ADD COLUMN "pay_meta" TEXT;
ALTER TABLE "deposit_topups" ADD COLUMN "gateway" TEXT NOT NULL DEFAULT 'ipaymu';
ALTER TABLE "deposit_topups" ADD COLUMN "pay_meta" TEXT;
