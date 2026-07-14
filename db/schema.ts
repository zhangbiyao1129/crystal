import { index, integer, sqliteTable, text, uniqueIndex } from "drizzle-orm/sqlite-core";

export const stones = sqliteTable(
  "stones",
  {
    id: text("id").primaryKey(),
    slug: text("slug").notNull(),
    name: text("name").notNull(),
    nameZh: text("name_zh").notNull(),
    note: text("note").notNull().default(""),
    noteZh: text("note_zh").notNull().default(""),
    origin: text("origin").notNull().default(""),
    originZh: text("origin_zh").notNull().default(""),
    priceCents: integer("price_cents").notNull(),
    tone: text("tone").notNull(),
    imageUrl: text("image_url").notNull().default(""),
    stock: integer("stock").notNull().default(0),
    sortOrder: integer("sort_order").notNull().default(0),
    active: integer("active").notNull().default(1),
    createdAt: integer("created_at").notNull(),
    updatedAt: integer("updated_at").notNull(),
  },
  (table) => ({
    slugIdx: uniqueIndex("stones_slug_idx").on(table.slug),
    activeIdx: index("stones_active_idx").on(table.active, table.sortOrder),
  }),
);
