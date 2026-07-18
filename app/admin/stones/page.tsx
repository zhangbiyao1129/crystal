"use client";

import { useState } from "react";
import { AdminSection, AdminShell, StatusBadge } from "../admin-shell";

type Stone = { id: string; sku: string; name: string; price: number; inventory: "finite" | "unlimited"; active: boolean };
const seed: Stone[] = [
  { id: "0198F2A0", sku: "AMZ-001", name: "Amazonite", price: 25, inventory: "finite", active: true },
  { id: "0198F2A1", sku: "QRT-002", name: "Clear Quartz", price: 20, inventory: "unlimited", active: true },
  { id: "0198F2A2", sku: "CIT-004", name: "Citrine", price: 30, inventory: "finite", active: true },
  { id: "0198F2A3", sku: "SMK-009", name: "Smoky Quartz", price: 28, inventory: "finite", active: false },
];

export default function AdminStones() {
  const [stones, setStones] = useState(seed);
  const [draft, setDraft] = useState({ sku: "", name: "", price: "25" });
  const [notice, setNotice] = useState("");

  function createStone(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!draft.sku.trim() || !draft.name.trim()) return;
    setStones((current) => [...current, { id: `0198F2${current.length + 4}`, sku: draft.sku.toUpperCase(), name: draft.name, price: Number(draft.price), inventory: "finite", active: true }]);
    setDraft({ sku: "", name: "", price: "25" });
    setNotice("Stone staged locally. Submit through the API when the admin session is connected.");
  }

  return (
    <AdminShell title="Stones" description="Manage the catalog, price intervals and verified upload bindings.">
      <div className="admin-content-grid">
        <AdminSection title="Catalog" description="Active and inactive stones share the same audit trail.">
          <div className="admin-table-wrap">
            <table className="admin-table">
              <thead><tr><th>Stone</th><th>SKU</th><th>Price</th><th>Inventory</th><th>Status</th></tr></thead>
              <tbody>{stones.map((stone) => <tr key={stone.id}><td><strong>{stone.name}</strong><small className="admin-table-sub">{stone.id}</small></td><td>{stone.sku}</td><td>${stone.price.toFixed(2)}</td><td>{stone.inventory}</td><td><StatusBadge tone={stone.active ? "green" : "neutral"}>{stone.active ? "Active" : "Inactive"}</StatusBadge></td></tr>)}</tbody>
            </table>
          </div>
        </AdminSection>

        <AdminSection title="Stage a stone" description="The API will reject pending or unowned image files.">
          <form className="admin-form" onSubmit={createStone}>
            <label>SKU<input value={draft.sku} onChange={(event) => setDraft({ ...draft, sku: event.target.value })} placeholder="AMZ-010" /></label>
            <label>Name<input value={draft.name} onChange={(event) => setDraft({ ...draft, name: event.target.value })} placeholder="Blue Lace Agate" /></label>
            <label>Unit price<input type="number" min="0" value={draft.price} onChange={(event) => setDraft({ ...draft, price: event.target.value })} /></label>
            <button className="admin-primary-button" type="submit">Stage stone</button>
            {notice ? <p className="admin-form-note">{notice}</p> : null}
          </form>
        </AdminSection>
      </div>
    </AdminShell>
  );
}
