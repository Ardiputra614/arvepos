CREATE TABLE login_attempts (
	id text PRIMARY KEY NOT NULL,
	attempt_key text NOT NULL,
	expires_at integer NOT NULL
);
--> statement-breakpoint
CREATE INDEX login_attempts_key_idx ON login_attempts (attempt_key, expires_at);
--> statement-breakpoint
CREATE INDEX login_attempts_expires_idx ON login_attempts (expires_at);
