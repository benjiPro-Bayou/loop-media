import { useAuth } from "@loop/auth";
import { OpsShell, useLocation, type OpsNavItem } from "@loop/ui/ops";
import type { ReactNode } from "react";

// Ledger · Finance frame (design board "Ops portals", F screens).
export function FinanceShell({ crumb, title, actions, children }: { crumb: string; title: ReactNode; actions?: ReactNode; children: ReactNode }) {
  const { user, signOut } = useAuth();
  const { path } = useLocation();
  const item = (href: string, icon: string, label: string): OpsNavItem => ({ href, icon, label, current: href === "/" ? path === "/" : path.startsWith(href) });
  const name = (user?.profile.preferred_username as string | undefined) ?? "finance";
  return (
    <OpsShell
      product="LEDGER"
      productLabel="Ledger · Finance"
      nav={[
        { section: "Finance", items: [item("/", "monitoring", "Overview")] },
        { section: "Money in", items: [item("/advertisers", "campaign", "Advertiser billing"), item("/coins", "toll", "Coins and gifts")] },
        { section: "Money out", items: [item("/payouts", "payments", "Payouts"), item("/payees", "group", "Payees")] },
        { section: "Books", items: [item("/journal", "menu_book", "Ledger journal")] },
      ]}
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
