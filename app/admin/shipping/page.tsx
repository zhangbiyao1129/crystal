"use client";

import { useState } from "react";
import { AdminSection, AdminShell, StatusBadge } from "../admin-shell";

export default function AdminShipping() {
  const [name, setName] = useState("US Standard Shipping");
  const [amount, setAmount] = useState("5.00");
  const [notice, setNotice] = useState("");

  function replaceRate(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setNotice(`US rate staged at $${Number(amount).toFixed(2)}. The API will close the previous active interval atomically.`);
  }

  return (
    <AdminShell title="Shipping" description="Keep one active US rate while preserving the previous configuration in audit history.">
      <div className="admin-content-grid">
        <AdminSection title="Active US rate" description="This is the only rate used for new checkout quotes.">
          <div className="admin-rate-card">
            <div><span className="admin-rate-label">CURRENT</span><h3>{name}</h3><p>United States / USD</p></div>
            <strong>${Number(amount).toFixed(2)}</strong>
            <StatusBadge tone="green">Active</StatusBadge>
          </div>
          <div className="admin-rate-history"><div><span>Previous</span><strong>US Standard Shipping</strong><small>$5.00 · closed Jul 12</small></div><div><span>Audit</span><strong>1 active interval</strong><small>Replacement is transactional</small></div></div>
        </AdminSection>

        <AdminSection title="Replace active rate" description="A reason is required and the payment provider is not called.">
          <form className="admin-form" onSubmit={replaceRate}>
            <label>Rate name<input value={name} onChange={(event) => setName(event.target.value)} /></label>
            <label>Amount in USD<input type="number" min="0" step="0.01" value={amount} onChange={(event) => setAmount(event.target.value)} /></label>
            <label>Reason<textarea defaultValue="Carrier pricing update" rows={3} /></label>
            <button className="admin-primary-button" type="submit">Replace active rate</button>
            {notice ? <p className="admin-form-note">{notice}</p> : null}
          </form>
        </AdminSection>
      </div>
    </AdminShell>
  );
}
