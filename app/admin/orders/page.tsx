"use client";

import { useState } from "react";
import { AdminSection, AdminShell, StatusBadge } from "../admin-shell";

type OrderStatus = "paid" | "in_production" | "shipped" | "delivered";
type AdminOrder = { id: string; customer: string; total: string; status: OrderStatus; created: string };

const initialOrders: AdminOrder[] = [
  { id: "AURA-0198F2", customer: "Mika Chen", total: "$148.00", status: "paid", created: "Today, 09:42" },
  { id: "AURA-0198E1", customer: "Jo Morgan", total: "$92.00", status: "in_production", created: "Today, 08:16" },
  { id: "AURA-0198D0", customer: "Ari Park", total: "$176.00", status: "shipped", created: "Yesterday" },
  { id: "AURA-0198C4", customer: "Nora Bell", total: "$120.00", status: "delivered", created: "Yesterday" },
];

const labels: Record<OrderStatus, string> = { paid: "Paid", in_production: "In production", shipped: "Shipped", delivered: "Delivered" };
const tones: Record<OrderStatus, string> = { paid: "blue", in_production: "amber", shipped: "coral", delivered: "green" };

export default function AdminOrders() {
  const [orders, setOrders] = useState(initialOrders);
  const [filter, setFilter] = useState<"all" | OrderStatus>("all");
  const visible = filter === "all" ? orders : orders.filter((order) => order.status === filter);

  function advance(order: AdminOrder) {
    const next: Record<OrderStatus, OrderStatus | null> = { paid: "in_production", in_production: "shipped", shipped: "delivered", delivered: null };
    const nextStatus = next[order.status];
    if (!nextStatus) return;
    setOrders((current) => current.map((item) => item.id === order.id ? { ...item, status: nextStatus } : item));
  }

  return (
    <AdminShell title="Orders" description="Move fulfillment forward while payment remains outside this environment.">
      <AdminSection title="Fulfillment queue" description="Only valid workflow transitions are offered.">
        <div className="admin-toolbar">
          <div className="admin-segmented" role="group" aria-label="Order status filter">
            {(["all", "paid", "in_production", "shipped", "delivered"] as const).map((value) => <button className={filter === value ? "active" : ""} key={value} type="button" onClick={() => setFilter(value)}>{value === "all" ? "All" : labels[value]}</button>)}
          </div>
          <span className="admin-toolbar-note">{visible.length} visible orders</span>
        </div>
        <div className="admin-table-wrap">
          <table className="admin-table">
            <thead><tr><th>Order</th><th>Customer</th><th>Total</th><th>Status</th><th>Created</th><th aria-label="Actions" /></tr></thead>
            <tbody>
              {visible.map((order) => <tr key={order.id}><td><strong>{order.id}</strong></td><td>{order.customer}</td><td>{order.total}</td><td><StatusBadge tone={tones[order.status]}>{labels[order.status]}</StatusBadge></td><td className="admin-muted">{order.created}</td><td>{order.status !== "delivered" ? <button className="admin-table-action" type="button" onClick={() => advance(order)}>Advance →</button> : <span className="admin-muted">Complete</span>}</td></tr>)}
            </tbody>
          </table>
        </div>
      </AdminSection>
    </AdminShell>
  );
}
