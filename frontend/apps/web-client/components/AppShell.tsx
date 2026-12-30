"use client";
import { unwrap } from "@loop/api-client";
import { Avatar, Icon, Logo } from "@loop/ui";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState, type ReactNode } from "react";
import { useApi } from "@/lib/api";

// Layout of the design's W1 Feed and W5 Upload: top bar with logo, search
// and Upload, left sidebar with navigation. On phones the sidebar becomes
// a bottom bar with the main items only (`more` items stay in the
// sidebar on wider screens and are reached from the profile on phones).
const NAV = [
  { href: "/", icon: "home", label: "For You" },
  { href: "/search", icon: "search", label: "Search" },
  { href: "/live", icon: "sensors", label: "LIVE" },
  { href: "/inbox", icon: "inbox", label: "Inbox" },
  { href: "/shop", icon: "shopping_bag", label: "Shop", more: true },
  { href: "/upload", icon: "add_box", label: "Upload" },
  { href: "/coins", icon: "toll", label: "Coins", more: true },
  { href: "/studio/analytics", icon: "insights", label: "Analytics", more: true },
  { href: "/seller", icon: "storefront", label: "Seller Center", more: true },
  { href: "/settings", icon: "settings", label: "Settings", more: true },
  { href: "/help", icon: "help", label: "Help", more: true },
];

function SearchBox() {
  const router = useRouter();
  const params = useSearchParams();
  const path = usePathname();
  const [q, setQ] = useState("");
  useEffect(() => {
    if (path === "/search") setQ(params.get("q") ?? "");
  }, [path, params]);
  return (
    <form
      role="search"
      className="web-search"
      onSubmit={(e) => {
        e.preventDefault();
        if (q.trim()) router.push(`/search?q=${encodeURIComponent(q.trim())}`);
      }}
    >
      <Icon name="search" size={20} />
      <input type="search" aria-label="Search Loop" placeholder="Search" maxLength={100} value={q} onChange={(e) => setQ(e.target.value)} />
    </form>
  );
}

function UnreadBadge() {
  const { api } = useApi();
  const [n, setN] = useState(0);
  useEffect(() => {
    const load = () =>
      api
        .GET("/notifications/unread")
        .then((r) => setN(unwrap(r).count))
        .catch(() => undefined);
    void load();
    const t = setInterval(load, 60_000);
    return () => clearInterval(t);
  }, [api]);
  return n > 0 ? <span className="nav-badge" aria-label={`${n} unread`}>{n > 99 ? "99+" : n}</span> : null;
}

export function AppShell({ children, studio = false, suffix }: { children: ReactNode; studio?: boolean; suffix?: string }) {
  const path = usePathname();
  const { me } = useApi();
  return (
    <div className="web-shell">
      <header className="web-top">
        <Link href="/">
          <Logo suffix={suffix ?? (studio ? "Studio" : undefined)} />
          <span className="sr-only"> home</span>
        </Link>
        <Suspense fallback={null}>
          <SearchBox />
        </Suspense>
        <div className="web-top-right">
          {!studio && !suffix && (
            <Link href="/upload" className="lp-btn web-upload-btn">
              <Icon name="add" size={20} /> Upload
            </Link>
          )}
          <Link href={me ? `/u/${me.id}` : "/settings"} className="web-me">
            <Avatar name={me?.display_name ?? me?.handle ?? "?"} src={me?.photo_url} size={36} />
            <span className="sr-only">Your profile{me ? `, @${me.handle}` : ""}</span>
          </Link>
        </div>
      </header>
      <nav className="web-side" aria-label="Main">
        {NAV.map((n) => (
          <Link key={n.href} href={n.href} className="web-nav" data-more={n.more ? "true" : undefined} aria-current={path === n.href || (n.href !== "/" && path.startsWith(`${n.href}/`)) ? "page" : undefined}>
            <Icon name={n.icon} filled={path === n.href || (n.href !== "/" && path.startsWith(`${n.href}/`))} />
            <span>{n.label}</span>
            {n.href === "/inbox" ? <UnreadBadge /> : null}
          </Link>
        ))}
      </nav>
      <main className="web-main">{children}</main>
    </div>
  );
}
