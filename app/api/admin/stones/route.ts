import { env } from "cloudflare:workers";
import { getAdminUser } from "@/app/admin/admin-auth";
import { ensureCatalogSeed } from "@/lib/catalog-server";

export const dynamic = "force-dynamic";

function denied(status: 401 | 403) {
  return Response.json({ error: status === 401 ? "Sign-in required" : "Administrator access required" }, { status });
}

export async function GET() {
  const user = await getAdminUser();
  if (!user) return denied(401);
  if (!env.DB) return Response.json({ error: "Catalog database is not configured" }, { status: 503 });

  try {
    await ensureCatalogSeed(env.DB);
    const result = await env.DB.prepare("SELECT id, name, name_zh AS nameZh, note, note_zh AS noteZh, origin, origin_zh AS originZh, price_cents AS priceCents, stock, image_url AS imageUrl, active FROM stones ORDER BY sort_order ASC, name ASC").all<Record<string, string | number>>();
    return Response.json({ items: result.results.map((stone) => ({ ...stone, price: Number(stone.priceCents) / 100, active: Boolean(stone.active) })) });
  } catch {
    return Response.json({ error: "Unable to read catalog" }, { status: 500 });
  }
}

export async function PATCH(request: Request) {
  const user = await getAdminUser();
  if (!user) return denied(401);
  if (!env.DB) return Response.json({ error: "Catalog database is not configured" }, { status: 503 });

  try {
    const payload = (await request.json()) as Record<string, unknown>;
    const id = typeof payload.id === "string" ? payload.id : "";
    const name = typeof payload.name === "string" ? payload.name.trim() : "";
    const nameZh = typeof payload.nameZh === "string" ? payload.nameZh.trim() : "";
    const note = typeof payload.note === "string" ? payload.note.trim() : "";
    const noteZh = typeof payload.noteZh === "string" ? payload.noteZh.trim() : "";
    const origin = typeof payload.origin === "string" ? payload.origin.trim() : "";
    const originZh = typeof payload.originZh === "string" ? payload.originZh.trim() : "";
    const imageUrl = typeof payload.imageUrl === "string" ? payload.imageUrl.trim() : "";
    const price = Number(payload.price);
    const stock = Number(payload.stock);
    const active = payload.active === true ? 1 : 0;

    if (!id || !name || !nameZh || !Number.isFinite(price) || price < 0 || !Number.isInteger(stock) || stock < 0) {
      return Response.json({ error: "Please check the required fields" }, { status: 400 });
    }

    const result = await env.DB.prepare("UPDATE stones SET name = ?, name_zh = ?, note = ?, note_zh = ?, origin = ?, origin_zh = ?, price_cents = ?, image_url = ?, stock = ?, active = ?, updated_at = ? WHERE id = ?")
      .bind(name, nameZh, note, noteZh, origin, originZh, Math.round(price * 100), imageUrl, stock, active, Date.now(), id)
      .run();

    if (!result.meta.changes) return Response.json({ error: "Stone not found" }, { status: 404 });
    return Response.json({ ok: true });
  } catch {
    return Response.json({ error: "Unable to save catalog" }, { status: 500 });
  }
}
