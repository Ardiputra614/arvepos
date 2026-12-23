-- Percobaan login yang bertahan setelah server dinyalakan ulang. Setara SQLite 0038_login_attempts.
CREATE TABLE "login_attempts" (
	"id" TEXT PRIMARY KEY NOT NULL,
	"attempt_key" TEXT NOT NULL,
	"expires_at" BIGINT NOT NULL
);
CREATE INDEX "login_attempts_key_idx" ON "login_attempts" ("attempt_key", "expires_at");
CREATE INDEX "login_attempts_expires_idx" ON "login_attempts" ("expires_at");
