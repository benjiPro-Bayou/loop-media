"use client";
import { AuthProvider, createUserManager, useAuth } from "@loop/auth";
import { Button, ProblemNotice } from "@loop/ui";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import { ApiProvider } from "@/lib/api";
import { config } from "@/lib/config";

/** Shows the app once signed in and on the page the visitor asked for: Keycloak
 * always returns to "/", which must not load the feed on the way. */
function Gate({ returnTo, children }: { returnTo: string | null; children: ReactNode }) {
  const { ready, failed, user, signIn } = useAuth();
  const path = usePathname();
  const [arrived, setArrived] = useState(false);
  const there = returnTo === null || arrived || path === returnTo.split(/[?#]/)[0];
  useEffect(() => {
    if (returnTo !== null && there) setArrived(true);
  }, [returnTo, there]);
  if (failed && !user) {
    return (
      <div className="lp-empty feed-empty">
        <ProblemNotice title="Couldn’t sign you in" detail="Loop didn’t answer. Check that it is running, then try again." />
        <Button variant="primary" onClick={() => void signIn(returnTo ?? sessionStorage.getItem("loop.signin.return") ?? "/").catch(() => undefined)}>
          Try again
        </Button>
      </div>
    );
  }
  if (!ready || !user || !there) {
    return <div className="lp-empty" aria-busy="true">Signing you in…</div>;
  }
  return <ApiProvider>{children}</ApiProvider>;
}

export function Providers({ children }: { children: ReactNode }) {
  const router = useRouter();
  const [returnTo, setReturnTo] = useState<string | null>(null);
  const [manager] = useState(() =>
    createUserManager({
      authority: config.oidcAuthority,
      clientId: config.oidcClientId,
      redirectUri: `${config.publicOrigin}/`,
      postLogoutRedirectUri: `${config.publicOrigin}/`,
    }),
  );
  return (
    <AuthProvider
      manager={manager}
      onReturn={(path) => {
        setReturnTo(path);
        router.replace(path);
      }}
      // /signup opens Keycloak's registration form instead of sign-in.
      extraParams={() => (window.location.pathname === "/signup" ? { prompt: "create" } : undefined)}
    >
      <Gate returnTo={returnTo}>{children}</Gate>
    </AuthProvider>
  );
}
