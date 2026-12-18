"use client";
import { Icon, Logo } from "@loop/ui";
import Link from "next/link";
import { useApi } from "@/lib/api";

// Sign-up on the web: visiting /signup signed out opens Keycloak's
// registration form (prompt=create), which checks the email address. Once
// the account exists the visitor lands here, signed in.
export default function SignUpPage() {
  const { me } = useApi();
  return (
    <main className="welcome">
      <div className="welcome-card">
        <Logo />
        <h1 className="page-h1">Welcome to Loop{me ? `, ${me.display_name}` : ""}</h1>
        <p className="muted">Your account is ready. Pick what you like so For You starts with videos for you, or go straight to watching.</p>
        <div className="row">
          <Link href="/settings" className="lp-btn">
            <Icon name="tune" size={18} /> Set preferences
          </Link>
          <Link href="/" className="lp-btn" data-variant="primary">
            Start watching
          </Link>
        </div>
      </div>
    </main>
  );
}
