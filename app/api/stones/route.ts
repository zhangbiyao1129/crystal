import { env } from "cloudflare:workers";
import { catalogStones } from "@/lib/catalog";

type StoneRow = {
  id: string;
  name: string;
  nameZh: string;
  note: string;
  noteZh: string;
  priceCents: number;
  tone: string;
};

function fallbackResponse() {
  return Response.json({ items: catalogStones, source: "fallback" });
}

export async function GET() {
  try {
    if (!env.DB) return fallbackResponse();

    const result = await env.DB.prepare(
      "SELECT id, name, name_zh AS nameZh, note, note_zh AS noteZh, price_cents AS priceCents, tone FROM stones WHERE active = 1 ORDER BY sort_order ASC, name ASC",
    ).all<StoneRow>();

    if (!result.results.length) return fallbackResponse();

    return Response.json({
      items: result.results.map((stone) => ({ ...stone, price: stone.priceCents / 100 })),
      source: "database",
    });
  } catch {
    // Keep the storefront readable while an unseeded or temporarily unavailable catalog is repaired.
    return fallbackResponse();
  }
}
