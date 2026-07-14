import { catalogStones } from "@/lib/catalog";

export async function ensureCatalogSeed(db: D1Database) {
  const now = Date.now();
  await db.batch(
    catalogStones.map((stone, index) =>
      db
        .prepare(
          "INSERT OR IGNORE INTO stones (id, slug, name, name_zh, note, note_zh, origin, origin_zh, price_cents, tone, image_url, stock, sort_order, active, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
        )
        .bind(
          stone.id, stone.id, stone.name, stone.nameZh, stone.note, stone.noteZh,
          "", "", Math.round(stone.price * 100), stone.tone, "/lumi-hero.png",
          0, index, 1, now, now,
        ),
    ),
  );
}
