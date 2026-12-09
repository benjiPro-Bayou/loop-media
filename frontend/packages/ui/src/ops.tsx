// Staff portal shell from the design's "Ops portals" board: product
// switcher and navigation on the left, breadcrumb, title and actions on top.
import type { ReactNode } from "react";
import { Icon } from "./index";

export interface OpsNavItem {
  href: string;
  icon: string;
  label: string;
  current?: boolean;
}

export function OpsShell({
  product,
  productLabel,
  nav,
  crumb,
  title,
  actions,
  user,
  onSignOut,
  children,
}: {
  /** Short product mark next to the logo, e.g. ADMIN or LEDGER. */
  product: string;
  /** Switcher label, e.g. "Ledger · Finance". */
  productLabel: string;
  nav: { section: string; items: OpsNavItem[] }[];
  crumb: string;
  title: ReactNode;
  actions?: ReactNode;
  user?: string;
  onSignOut?: () => void;
  children: ReactNode;
}) {
  return (
    <div className="op-app">
      <nav className="op-side" aria-label="Main">
        <div className="op-brand">
          loop<i>.</i>
          <small>{product}</small>
        </div>
        <div className="op-switch">
          <Icon name="apps" size={16} />
          <span className="op-side-text">{productLabel}</span>
        </div>
        {nav.map((s) => (
          <div key={s.section}>
            <div className="op-nsec">{s.section}</div>
            {s.items.map((n) => (
              <a key={n.href} href={n.href} className="op-ni" aria-current={n.current ? "page" : undefined}>
                <Icon name={n.icon} size={19} />
                <span className="op-side-text">{n.label}</span>
              </a>
            ))}
          </div>
        ))}
        {user ? (
          <div className="op-side-foot">
            <OpsAvatar name={user} />
            <span className="op-side-text">{user}</span>
            {onSignOut ? (
              <button type="button" onClick={onSignOut} aria-label="Sign out">
                <Icon name="logout" size={18} />
              </button>
            ) : null}
          </div>
        ) : null}
      </nav>
      <main className="op-main">
        <header className="op-top">
          <div>
            <div className="op-crumb">{crumb}</div>
            <h1 className="op-h1">{title}</h1>
          </div>
          <div className="op-grow" />
          {actions ? <div className="op-row">{actions}</div> : null}
        </header>
        <div className="op-pg">{children}</div>
      </main>
    </div>
  );
}

const TINTS = ["oklch(0.86 0.08 300)", "oklch(0.86 0.08 200)", "oklch(0.86 0.08 140)", "oklch(0.86 0.08 60)"];

export function OpsAvatar({ name }: { name: string }) {
  const tint = TINTS[[...name].reduce((a, c) => a + c.charCodeAt(0), 0) % TINTS.length];
  const ini = name
    .split(/[\s._-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]!.toUpperCase())
    .join("");
  return (
    <span className="op-av" style={{ background: tint }} aria-hidden="true">
      {ini}
    </span>
  );
}

export function OpsNotice({ tone = "error", children }: { tone?: "error" | "ok"; children: ReactNode }) {
  return (
    <div className="op-notice" data-tone={tone} role={tone === "error" ? "alert" : "status"}>
      {children}
    </div>
  );
}
