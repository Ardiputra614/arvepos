CREATE TABLE beta_testers (
	id text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL,
	user_id text,
	email text NOT NULL,
	created_at integer DEFAULT (unixepoch()) NOT NULL,
	FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE UNIQUE INDEX beta_testers_email_idx ON beta_testers (email);
--> statement-breakpoint
CREATE INDEX beta_testers_tenant_idx ON beta_testers (tenant_id);
