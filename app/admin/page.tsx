import Link from "next/link";
import { AdminSection, AdminShell, StatusBadge } from "./admin-shell";

const activity = [
  { action: "Role changed", target: "target@example.com", detail: "customer → operator", time: "2 min ago", tone: "blue" },
  { action: "Price updated", target: "M4 SQL Stone", detail: "$25.00 → $30.00", time: "18 min ago", tone: "amber" },
  { action: "Order moved", target: "AURA-0198F2", detail: "paid → in production", time: "42 min ago", tone: "green" },
  { action: "Shipping replaced", target: "US Priority", detail: "$12.00 active", time: "1 hr ago", tone: "coral" },
];

export default function AdminOverview() {
  return (
    <AdminShell
      title="Operations overview"
      description="A focused view of fulfillment, catalog changes and the non-payment workbench."
    >
      <div className="admin-stat-grid">
        <article className="admin-stat-card">
          <span>Open orders</span>
          <strong>18</strong>
          <small>4 ready for production</small>
        </article>
        <article className="admin-stat-card">
          <span>Active stones</span>
          <strong>24</strong>
          <small>3 need inventory review</small>
        </article>
        <article className="admin-stat-card">
          <span>Outbox health</span>
          <strong>99.8%</strong>
          <small><StatusBadge tone="green">Operational</StatusBadge></small>
        </article>
        <article className="admin-stat-card">
          <span>Payment state</span>
          <strong className="admin-muted-value">Offline</strong>
          <small>Awaiting provider credentials</small>
        </article>
      </div>

      <div className="admin-overview-grid">
        <AdminSection title="Work queue" description="The next actions that can proceed without payment credentials.">
          <div className="admin-queue-list">
            <Link href="/admin/orders" className="admin-queue-row">
              <div><strong>Move paid orders into production</strong><span>4 orders are ready for fulfillment</span></div>
              <span className="admin-arrow" aria-hidden="true">→</span>
            </Link>
            <Link href="/admin/stones" className="admin-queue-row">
              <div><strong>Review catalog pricing</strong><span>2 active prices changed this week</span></div>
              <span className="admin-arrow" aria-hidden="true">→</span>
            </Link>
            <Link href="/admin/shipping" className="admin-queue-row">
              <div><strong>Verify US shipping rate</strong><span>One active rate is required</span></div>
              <span className="admin-arrow" aria-hidden="true">→</span>
            </Link>
          </div>
        </AdminSection>

        <AdminSection title="System boundaries" description="Live payment calls stay disabled until the provider environment is ready.">
          <div className="admin-boundary">
            <div><span className="admin-boundary-line green" /><strong>Database transactions</strong><small>Verified on ThinkPad PostgreSQL</small></div>
            <div><span className="admin-boundary-line green" /><strong>Outbox worker</strong><small>Retry and dead-letter paths verified</small></div>
            <div><span className="admin-boundary-line amber" /><strong>Payment provider</strong><small>Explicitly deferred for final integration</small></div>
          </div>
        </AdminSection>
      </div>

      <AdminSection title="Recent audit activity" description="Sensitive snapshots stay server-side; this view exposes only safe business fields.">
        <div className="admin-table-wrap">
          <table className="admin-table">
            <thead><tr><th>Action</th><th>Target</th><th>Change</th><th>Time</th></tr></thead>
            <tbody>
              {activity.map((item) => <tr key={`${item.action}-${item.target}`}><td><StatusBadge tone={item.tone}>{item.action}</StatusBadge></td><td>{item.target}</td><td>{item.detail}</td><td className="admin-muted">{item.time}</td></tr>)}
            </tbody>
          </table>
        </div>
      </AdminSection>
    </AdminShell>
  );
}
