import type { ButtonHTMLAttributes, CSSProperties, ReactNode } from "react";

/** A Material Symbols Rounded icon, as used across the design. */
export function Icon({ name, size = 24, filled = false, label, style }: { name: string; size?: number; filled?: boolean; label?: string; style?: CSSProperties }) {
  return (
    <span className="lp-icon" data-filled={filled} style={{ fontSize: size, ...style }} aria-hidden={label ? undefined : true} aria-label={label} role={label ? "img" : undefined}>
      {name}
    </span>
  );
}

export function Logo({ suffix }: { suffix?: string }) {
  return (
    <span className="lp-logo">
      loop<b>.</b>
      {suffix ? <span style={{ fontSize: 13, fontWeight: 600, color: "var(--lp-muted)", marginLeft: 8, letterSpacing: 0 }}>{suffix}</span> : null}
    </span>
  );
}

const AVATAR_COLORS = ["oklch(0.8 0.1 60)", "oklch(0.8 0.1 200)", "oklch(0.85 0.15 85)", "oklch(0.8 0.1 300)", "oklch(0.8 0.12 200)"];

/** The profile photo (src), or initials on a colour chosen from the name, as in the design's avatars. */
export function Avatar({ name, size = 40, src }: { name: string; size?: number; src?: string | undefined }) {
  const initials = name.replace(/[^\p{L}\p{N} ._-]/gu, "").split(/[ ._-]+/).filter(Boolean).slice(0, 2).map((p) => p[0]?.toUpperCase()).join("") || "?";
  let h = 0;
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return (
    <span className="lp-avatar" style={{ width: size, height: size, fontSize: size * 0.36, background: AVATAR_COLORS[h % AVATAR_COLORS.length] }} aria-hidden>
      {src ? <img src={src} alt="" loading="lazy" /> : initials}
    </span>
  );
}

export function Button({ variant = "secondary", children, ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "secondary" | "ghost"; children: ReactNode }) {
  return (
    <button type="button" className="lp-btn" data-variant={variant} {...rest}>
      {children}
    </button>
  );
}

export function Toggle({ checked, onChange, label }: { checked: boolean; onChange: (v: boolean) => void; label: string }) {
  return <button type="button" role="switch" aria-checked={checked} aria-label={label} className="lp-toggle" onClick={() => onChange(!checked)} />;
}

/** Shows an API problem (RFC 9457) to the user. */
export function ProblemNotice({ title, detail }: { title: string; detail?: string | undefined }) {
  return (
    <div className="lp-problem" role="alert">
      <strong>{title}</strong>
      {detail ? <div>{detail}</div> : null}
    </div>
  );
}

/** Compact counts as in the design: 18.2K, 3.1M. */
export function formatCount(n: number): string {
  if (n < 1000) return String(n);
  if (n < 1_000_000) return `${(n / 1000).toFixed(n < 10_000 ? 1 : 0).replace(/\.0$/, "")}K`;
  return `${(n / 1_000_000).toFixed(1).replace(/\.0$/, "")}M`;
}

/** "2d ago" style times, as in the design. */
export function timeAgo(iso: string, now = Date.now()): string {
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  if (s < 60) return "now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  if (s < 7 * 86400) return `${Math.floor(s / 86400)}d ago`;
  return new Date(iso).toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

/**
 * Keyboard support for a role="tablist" (WAI-ARIA tabs pattern): arrow
 * keys, Home and End move to another tab and select it. Put it on the
 * tablist, and give only the selected tab tabIndex 0 (the others -1), so
 * Tab enters the list once and leaves it.
 */
export function onTabListKeyDown(e: import("react").KeyboardEvent<HTMLElement>) {
  const tabs = Array.from(e.currentTarget.querySelectorAll<HTMLElement>('[role="tab"]'));
  const i = tabs.indexOf(document.activeElement as HTMLElement);
  if (i < 0 || tabs.length < 2) return;
  const n = tabs.length;
  const j = { ArrowRight: (i + 1) % n, ArrowDown: (i + 1) % n, ArrowLeft: (i - 1 + n) % n, ArrowUp: (i - 1 + n) % n, Home: 0, End: n - 1 }[e.key];
  if (j === undefined) return;
  e.preventDefault();
  tabs[j]!.focus();
  tabs[j]!.click();
}
