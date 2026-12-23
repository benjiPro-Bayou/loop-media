// Staff portal shell from the design's "Ops portals" board: product
// switcher and navigation on the left, breadcrumb, title and actions on top.
import { useEffect, useState, type AnchorHTMLAttributes, type ReactNode } from "react";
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
              <OpsLink key={n.href} to={n.href} className="op-ni" aria-current={n.current ? "page" : undefined}>
                <Icon name={n.icon} size={19} />
                <span className="op-side-text">{n.label}</span>
              </OpsLink>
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

export function OpsAvatar({ name, src }: { name: string; src?: string | undefined }) {
  const tint = TINTS[[...name].reduce((a, c) => a + c.charCodeAt(0), 0) % TINTS.length];
  const ini = name
    .split(/[\s._-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]!.toUpperCase())
    .join("");
  return (
    <span className="op-av" style={{ background: tint }} aria-hidden="true">
      {src ? <img src={src} alt="" style={{ width: "100%", height: "100%", borderRadius: "inherit", objectFit: "cover" }} /> : ini}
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

// Path routing for the portals (static single-page apps; the static server
// answers every path with index.html).
const listeners = new Set<() => void>();
if (typeof window !== "undefined") window.addEventListener("popstate", () => listeners.forEach((l) => l()));

/** Goes to an in-portal path without a reload. */
export function navigate(to: string) {
  if (to === window.location.pathname + window.location.search) return;
  window.history.pushState({}, "", to);
  window.scrollTo(0, 0);
  listeners.forEach((l) => l());
}

/** The current path and query, re-rendering on navigation. */
export function useLocation(): { path: string; query: URLSearchParams } {
  const [, tick] = useState(0);
  useEffect(() => {
    const l = () => tick((n) => n + 1);
    listeners.add(l);
    return () => {
      listeners.delete(l);
    };
  }, []);
  return { path: window.location.pathname, query: new URLSearchParams(window.location.search) };
}

/** An in-portal link: a real <a> for new tabs, client navigation on plain clicks. */
export function OpsLink({ to, children, ...rest }: { to: string; children: ReactNode } & Omit<AnchorHTMLAttributes<HTMLAnchorElement>, "href">) {
  return (
    <a
      href={to}
      {...rest}
      onClick={(e) => {
        rest.onClick?.(e);
        if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        e.preventDefault();
        navigate(to);
      }}
    >
      {children}
    </a>
  );
}

/** "3m", "2h 14m", "4d": time since an instant, for queues. */
export function age(iso: string, now = Date.now()): string {
  const m = Math.max(0, Math.floor((now - new Date(iso).getTime()) / 60000));
  if (m < 60) return `${m}m`;
  const h = Math.floor(m / 60);
  if (h < 24) return m % 60 ? `${h}h ${m % 60}m` : `${h}h`;
  return `${Math.floor(h / 24)}d`;
}
