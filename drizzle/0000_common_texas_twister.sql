CREATE TABLE `stones` (
	`id` text PRIMARY KEY NOT NULL,
	`slug` text NOT NULL,
	`name` text NOT NULL,
	`name_zh` text NOT NULL,
	`note` text DEFAULT '' NOT NULL,
	`note_zh` text DEFAULT '' NOT NULL,
	`origin` text DEFAULT '' NOT NULL,
	`origin_zh` text DEFAULT '' NOT NULL,
	`price_cents` integer NOT NULL,
	`tone` text NOT NULL,
	`image_url` text DEFAULT '' NOT NULL,
	`stock` integer DEFAULT 0 NOT NULL,
	`sort_order` integer DEFAULT 0 NOT NULL,
	`active` integer DEFAULT 1 NOT NULL,
	`created_at` integer NOT NULL,
	`updated_at` integer NOT NULL
);
--> statement-breakpoint
CREATE UNIQUE INDEX `stones_slug_idx` ON `stones` (`slug`);--> statement-breakpoint
CREATE INDEX `stones_active_idx` ON `stones` (`active`,`sort_order`);