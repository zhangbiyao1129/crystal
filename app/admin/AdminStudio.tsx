"use client";

import { useEffect, useState } from "react";

type AdminStone = {
  id: string;
  name: string;
  nameZh: string;
  note: string;
  noteZh: string;
  origin: string;
  originZh: string;
  price: number;
  stock: number;
  imageUrl: string;
  active: boolean;
};

type Props = { email: string; canManage: boolean };

export default function AdminStudio({ email, canManage }: Props) {
  const [stones, setStones] = useState<AdminStone[]>([]);
  const [loading, setLoading] = useState(canManage);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [saving, setSaving] = useState("");

  useEffect(() => {
    if (!canManage) return;
    fetch("/api/admin/stones", { cache: "no-store" })
      .then(async (response) => {
        const payload = await response.json();
        if (!response.ok) throw new Error(payload.error ?? "Unable to load catalog");
        return payload as { items: AdminStone[] };
      })
      .then((payload) => setStones(payload.items))
      .catch((reason: Error) => setError(reason.message))
      .finally(() => setLoading(false));
  }, [canManage]);

  const updateStone = (id: string, field: keyof AdminStone, value: string | number | boolean) => {
    setStones((current) => current.map((stone) => (stone.id === id ? { ...stone, [field]: value } : stone)));
  };

  const saveStone = async (stone: AdminStone) => {
    setSaving(stone.id);
    setError("");
    setNotice("");
    try {
      const response = await fetch("/api/admin/stones", {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(stone),
      });
      const payload = await response.json();
      if (!response.ok) throw new Error(payload.error ?? "Unable to save stone");
      setNotice(`${stone.name} saved.`);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Unable to save stone");
    } finally {
      setSaving("");
    }
  };

  return (
    <main className="admin-page">
      <header className="admin-header">
        <div>
          <a className="brand admin-brand" href="/" aria-label="Back to AURA storefront"><span className="brand-mark">A</span><span>AURA</span></a>
          <p className="admin-kicker">CATALOG CONTROL / 商品管理</p>
          <h1>Keep the collection luminous.</h1>
          <p>Update the live crystal catalog from one quiet workspace.</p>
        </div>
        <div className="admin-account"><span>Signed in as</span><strong>{email}</strong><a href="/signout-with-chatgpt?return_to=/">Sign out</a></div>
      </header>

      {!canManage ? (
        <section className="admin-lockout">
          <p className="admin-kicker">ACCESS NOT CONFIGURED / 尚未配置权限</p>
          <h2>This account is signed in, but it is not the store administrator.</h2>
          <p>Ask the site owner to configure the administrator email before editing catalog data.</p>
        </section>
      ) : (
        <section className="admin-content">
          <div className="admin-toolbar"><div><span className="admin-kicker">AURA MINERAL LIBRARY</span><h2>Crystal catalog</h2></div><a className="admin-back" href="/">View storefront <span>→</span></a></div>
          {loading && <p className="admin-state">Loading catalog…</p>}
          {error && <p className="admin-error" role="alert">{error}</p>}
          {notice && <p className="admin-notice" role="status">{notice}</p>}
          <div className="admin-list">
            {stones.map((stone) => (
              <article className="admin-row" key={stone.id}>
                <div className={`admin-swatch tone-${stone.id}`} aria-hidden="true" />
                <div className="admin-fields">
                  <div className="admin-row-heading"><div><strong>{stone.name}</strong><span>{stone.id}</span></div><label className="admin-toggle"><input type="checkbox" checked={stone.active} onChange={(event) => updateStone(stone.id, "active", event.target.checked)} /><span>Live / 上架</span></label></div>
                  <div className="admin-grid admin-grid-two"><label>English name<input value={stone.name} onChange={(event) => updateStone(stone.id, "name", event.target.value)} /></label><label>中文名称<input value={stone.nameZh} onChange={(event) => updateStone(stone.id, "nameZh", event.target.value)} /></label></div>
                  <div className="admin-grid admin-grid-two"><label>English note<input value={stone.note} onChange={(event) => updateStone(stone.id, "note", event.target.value)} /></label><label>中文描述<input value={stone.noteZh} onChange={(event) => updateStone(stone.id, "noteZh", event.target.value)} /></label></div>
                  <div className="admin-grid admin-grid-three"><label>Price / USD<input type="number" min="0" step="0.01" value={stone.price} onChange={(event) => updateStone(stone.id, "price", Number(event.target.value))} /></label><label>Stock / 库存<input type="number" min="0" step="1" value={stone.stock} onChange={(event) => updateStone(stone.id, "stock", Number(event.target.value))} /></label><label>Image path / 图片地址<input value={stone.imageUrl} onChange={(event) => updateStone(stone.id, "imageUrl", event.target.value)} /></label></div>
                  <div className="admin-grid admin-grid-two"><label>Origin<input value={stone.origin} onChange={(event) => updateStone(stone.id, "origin", event.target.value)} /></label><label>产地<input value={stone.originZh} onChange={(event) => updateStone(stone.id, "originZh", event.target.value)} /></label></div>
                  <button className="admin-save" type="button" disabled={saving === stone.id} onClick={() => saveStone(stone)}>{saving === stone.id ? "Saving…" : "Save changes / 保存修改"}</button>
                </div>
              </article>
            ))}
          </div>
        </section>
      )}
    </main>
  );
}
