"use client";
import { Avatar, Icon, Logo } from "@loop/ui";
import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { useApi } from "@/lib/api";

// Layout of the design's W1 Feed and W5 Upload: top bar with logo and
// Upload, left sidebar with navigation. Items whose features have no API
// yet (search, messages, following) are left out until they do.
const NAV = [
  { href: "/", icon: "home", label: "For You" },
  { href: "/live", icon: "sensors", label: "LIVE" },
  { href: "/shop", icon: "shopping_bag", label: "Shop" },
  { href: "/upload", icon: "add_box", label: "Upload" },
  { href: "/studio/analytics", icon: "insights", label: "Analytics" },
  { href: "/seller", icon: "storefront", label: "Seller Center" },
];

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
        <div className="web-top-right">
          {!studio && !suffix && (
            <Link href="/upload" className="lp-btn web-upload-btn">
              <Icon name="add" size={20} /> Upload
            </Link>
          )}
          <span title={me ? `@${me.handle}` : undefined}>
            <Avatar name={me?.display_name ?? me?.handle ?? "?"} size={36} />
          </span>
        </div>
      </header>
      <nav className="web-side" aria-label="Main">
        {NAV.map((n) => (
          <Link key={n.href} href={n.href} className="web-nav" aria-current={path === n.href || (n.href !== "/" && path.startsWith(`${n.href}/`)) ? "page" : undefined}>
            <Icon name={n.icon} filled={path === n.href || (n.href !== "/" && path.startsWith(`${n.href}/`))} />
            <span>{n.label}</span>
          </Link>
        ))}
      </nav>
      <main className="web-main">{children}</main>
    </div>
  );
}
