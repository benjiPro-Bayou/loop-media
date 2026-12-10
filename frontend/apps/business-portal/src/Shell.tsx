import { useAuth } from "@loop/auth";
import { age, OpsLink, OpsNotice, OpsShell, useLocation, type OpsNavItem } from "@loop/ui/ops";
import type { ReactNode } from "react";
import { useAdsData } from "./data";
import { REASON_LABEL } from "./format";

// Design O2 Ads ops: KPI tiles, then tabs for creative review,
// advertisers and campaigns. The design's Billing & credit and Brand
// safety tabs need invoicing, credit lines and ad delivery, which do not
// exist yet (ADR 0019), so they are not shown.
const TABS = [
  { href: "/", icon: "fact_check", label: "Creative review" },
  { href: "/advertisers", icon: "storefront", label: "Advertisers" },
  { href: "/campaigns", icon: "campaign", label: "Campaigns" },
] as const;

export function AdsShell({ actions, children }: { actions?: ReactNode; children: ReactNode }) {
  const { user, signOut } = useAuth();
  const { path } = useLocation();
  const { stats, error } = useAdsData();
  const current = (href: string) => (href === "/" ? path === "/" : path.startsWith(href));
  const nav: OpsNavItem[] = TABS.map((t) => ({ ...t, current: current(t.href) }));
  const name = (user?.profile.preferred_username as string | undefined) ?? "ads";
  const top = stats?.top_reject_reasons[0];
  const badge = (href: string) =>
    !stats ? null : href === "/" ? stats.in_review.toLocaleString() : href === "/advertisers" && stats.kyb_pending ? `${stats.kyb_pending} KYB` : null;
  return (
    <OpsShell
      product="ADS"
      productLabel="Business · Ads ops"
      nav={[{ section: "Revenue operations", items: nav }]}
      crumb="Revenue operations"
      title="Ads operations"
      actions={actions}
      user={name}
      onSignOut={() => void signOut()}
    >
      {error ? <OpsNotice>Could not load ads data: {error}</OpsNotice> : null}
      <div className="op-grid op-kpis bp-kpis">
        <div className="op-card op-kpi" data-variant="ink">
          <span className="kl">Creatives in review</span>
          <span className="kv">{stats ? stats.in_review.toLocaleString() : "—"}</span>
          <span className="op-mono">{stats?.oldest_in_review_at ? `oldest ${age(stats.oldest_in_review_at)}` : "queue clear"}</span>
        </div>
        <div className="op-card op-kpi">
          <span className="kl">Reviewed · 30 days</span>
          <span className="kv">{stats ? stats.reviewed_30d.toLocaleString() : "—"}</span>
          <span className="op-mono op-mu">
            {stats ? `${stats.rejected_30d.toLocaleString()} rejected${top ? ` · top: ${REASON_LABEL[top.reason].toLowerCase()}` : ""}` : ""}
          </span>
        </div>
        <div className="op-card op-kpi">
          <span className="kl">Advertisers awaiting KYB</span>
          <span className="kv">{stats ? stats.kyb_pending.toLocaleString() : "—"}</span>
          <span className="op-mono op-mu">{stats?.oldest_kyb_pending_at ? `oldest ${age(stats.oldest_kyb_pending_at)}` : "none waiting"}</span>
        </div>
        <div className="op-card op-kpi">
          <span className="kl">Running campaigns</span>
          <span className="kv">{stats ? stats.running.toLocaleString() : "—"}</span>
          <span className="op-mono op-mu">approved, dates include today</span>
        </div>
      </div>
      <nav className="bp-tabs" aria-label="Ads operations">
        {TABS.map((t) => (
          <OpsLink key={t.href} to={t.href} className="bp-tab" aria-current={current(t.href) ? "page" : undefined}>
            {t.label}
            {badge(t.href) ? <span className="bp-count">{badge(t.href)}</span> : null}
          </OpsLink>
        ))}
      </nav>
      {children}
    </OpsShell>
  );
}
