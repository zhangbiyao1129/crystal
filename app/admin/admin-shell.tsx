"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

const navigation = [
  { href: "/admin", label: "Overview", key: "overview" },
  { href: "/admin/orders", label: "Orders", key: "orders" },
  { href: "/admin/stones", label: "Stones", key: "stones" },
  { href: "/admin/users", label: "Users", key: "users" },
  { href: "/admin/shipping", label: "Shipping", key: "shipping" },
];

export function AdminShell({
  eyebrow = "AURA OPERATIONS",
  title,
  description,
  children,
}: {
  eyebrow?: string;
  title: string;
  description: string;
  children: ReactNode;
}) {
  const pathname = usePathname();

  return (
    <main className="admin-app">
      <aside className="admin-sidebar">
        <Link className="admin-brand" href="/admin">
          <span className="admin-brand-mark">A</span>
          <span>AURA</span>
          <small>Operations</small>
        </Link>
        <nav className="admin-nav" aria-label="Operations navigation">
          {navigation.map((item) => {
            const active =
              item.key === "overview"
                ? pathname === "/admin"
                : pathname.startsWith(item.href);
            return (
              <Link className={active ? "active" : ""} href={item.href} key={item.href}>
                <span className="admin-nav-dot" aria-hidden="true" />
                {item.label}
              </Link>
            );
          })}
        </nav>
        <div className="admin-sidebar-footer">
          <span className="admin-status-dot" aria-hidden="true" />
          <div>
            <strong>Workspace ready</strong>
            <small>Payment provider offline</small>
          </div>
        </div>
      </aside>

      <section className="admin-content">
        <header className="admin-topbar">
          <div>
            <p className="admin-eyebrow">{eyebrow}</p>
            <h1>{title}</h1>
            <p className="admin-description">{description}</p>
          </div>
          <div className="admin-topbar-meta">
            <span className="admin-chip">SANDBOX</span>
            <span className="admin-user">Admin workspace</span>
          </div>
        </header>
        {children}
      </section>
    </main>
  );
}

export function AdminSection({
  title,
  description,
  children,
  action,
}: {
  title: string;
  description?: string;
  children: ReactNode;
  action?: ReactNode;
}) {
  return (
    <section className="admin-section">
      <div className="admin-section-heading">
        <div>
          <h2>{title}</h2>
          {description ? <p>{description}</p> : null}
        </div>
        {action}
      </div>
      {children}
    </section>
  );
}

export function StatusBadge({ children, tone = "neutral" }: { children: ReactNode; tone?: string }) {
  return <span className={`admin-status ${tone}`}>{children}</span>;
}
