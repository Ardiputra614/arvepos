CREATE TABLE play_subscriptions (
	purchase_token text PRIMARY KEY NOT NULL,
	tenant_id text NOT NULL,
	product_id text NOT NULL,
	state text NOT NULL,
	auto_renew integer DEFAULT 0 NOT NULL,
	acknowledged integer DEFAULT 0 NOT NULL,
	test integer DEFAULT 0 NOT NULL,
	expires_at integer DEFAULT 0 NOT NULL,
	credited_until integer DEFAULT 0 NOT NULL,
	replaced_by text,
	done integer DEFAULT 0 NOT NULL,
	checked_at integer NOT NULL,
	created_at integer NOT NULL,
	FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON UPDATE no action ON DELETE cascade
);
--> statement-breakpoint
CREATE INDEX play_subscriptions_tenant_idx ON play_subscriptions (tenant_id);
--> statement-breakpoint
CREATE INDEX play_subscriptions_check_idx ON play_subscriptions (done, checked_at);
