import { rolesOf, useAuth } from "@loop/auth";
import { OpsShell, useLocation, type OpsNavItem } from "@loop/ui/ops";
import type { ReactNode } from "react";

// Admin portal frame: navigation follows the signed-in user's roles
// (moderators see Trust & Safety, admins see Platform). core-api checks the
// role and step-up MFA on every call; this only hides what would be refused.
export function useRoles() {
  const { user } = useAuth();
  const roles = rolesOf(user);
  return {
    moderator: roles.includes("moderator"),
    admin: roles.includes("admin"),
  };
}

export function AdminShell({ crumb, title, actions, children }: { crumb: string; title: ReactNode; actions?: ReactNode; children: ReactNode }) {
  const { user, signOut } = useAuth();
  const { path } = useLocation();
  const { moderator, admin } = useRoles();
  const item = (href: string, icon: string, label: string): OpsNavItem => ({
    href,
    icon,
    label,
    current: href === "/" ? path === "/" : path === href || path.startsWith(`${href}/`),
  });
  const nav: { section: string; items: OpsNavItem[] }[] = [];
  if (moderator)
    nav.push({
      section: "Trust & Safety",
      items: [item("/", "monitoring", "Overview"), item("/reports", "flag", "Abuse reports"), item("/appeals", "gavel", "Appeals"), item("/safety", "shield", "Child safety"), item("/rules", "rule", "Rules & filters"), item("/live", "live_tv", "LIVE monitor")],
    });
  if (moderator)
    nav.push({
      section: "Manage",
      items: [item("/users", "group", "Users"), item("/content", "video_library", "Content"), item("/shop", "storefront", "Shop review")],
    });
  if (admin)
    nav.push({
      section: "Platform",
      items: [item("/audit", "history", "Audit trail"), item("/logs", "receipt_long", "Logs"), item("/dead-letters", "move_to_inbox", "Dead letters"), item("/connectors", "cable", "Connectors"), item("/roles", "admin_panel_settings", "Roles & access")],
    });
  const name = (user?.profile.preferred_username as string | undefined) ?? "staff";
  return (
    <OpsShell
      product="ADMIN"
      productLabel="Admin · Platform"
      nav={nav}
      crumb={crumb}
      title={title}
      actions={actions}
      user={name}
      onSignOut={() => void signOut()}
    >
      {children}
    </OpsShell>
  );
}
