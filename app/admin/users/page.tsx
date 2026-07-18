"use client";

import { useState } from "react";
import { AdminSection, AdminShell, StatusBadge } from "../admin-shell";

type Role = "customer" | "operator" | "admin";
type User = { id: string; email: string; role: Role; joined: string };
const initialUsers: User[] = [
  { id: "0198F2A0", email: "mika@example.com", role: "customer", joined: "Jul 18, 2026" },
  { id: "0198F2A1", email: "jo@example.com", role: "operator", joined: "Jul 17, 2026" },
  { id: "0198F2A2", email: "ari@example.com", role: "customer", joined: "Jul 14, 2026" },
  { id: "0198F2A3", email: "ops@aura.local", role: "admin", joined: "Jul 02, 2026" },
];

const roleTone: Record<Role, string> = { customer: "neutral", operator: "blue", admin: "coral" };

export default function AdminUsers() {
  const [users, setUsers] = useState(initialUsers);
  const [notice, setNotice] = useState("");

  function changeRole(id: string, role: Role) {
    setUsers((current) => current.map((user) => user.id === id ? { ...user, role } : user));
    setNotice("Role change staged locally and recorded in the preview audit stream.");
  }

  return (
    <AdminShell title="Users" description="Control operator access with an auditable role change workflow.">
      <AdminSection title="Team and customers" description="Roles are customer < operator < admin. Every change requires a reason in the API.">
        <div className="admin-table-wrap">
          <table className="admin-table">
            <thead><tr><th>User</th><th>Joined</th><th>Role</th><th>Access</th></tr></thead>
            <tbody>{users.map((user) => <tr key={user.id}><td><strong>{user.email}</strong><small className="admin-table-sub">{user.id}</small></td><td className="admin-muted">{user.joined}</td><td><StatusBadge tone={roleTone[user.role]}>{user.role}</StatusBadge></td><td><select className="admin-select" value={user.role} onChange={(event) => changeRole(user.id, event.target.value as Role)} aria-label={`Change role for ${user.email}`}><option value="customer">Customer</option><option value="operator">Operator</option><option value="admin">Admin</option></select></td></tr>)}</tbody>
          </table>
        </div>
        {notice ? <p className="admin-inline-notice">{notice}</p> : null}
      </AdminSection>
    </AdminShell>
  );
}
