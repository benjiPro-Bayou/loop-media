"use client";
import { AuthProvider, createUserManager, useAuth } from "@loop/auth";
import { useRouter } from "next/navigation";
import { useState, type ReactNode } from "react";
import { ApiProvider } from "@/lib/api";
import { config } from "@/lib/config";

function Gate({ children }: { children: ReactNode }) {
  const { ready, user } = useAuth();
  if (!ready || !user) {
    return <div className="lp-empty" aria-busy="true">Signing you in…</div>;
  }
  return <ApiProvider>{children}</ApiProvider>;
}

export function Providers({ children }: { children: ReactNode }) {
  const router = useRouter();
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
      onReturn={(path) => router.replace(path)}
      // /signup opens Keycloak's registration form instead of sign-in.
      extraParams={() => (window.location.pathname === "/signup" ? { prompt: "create" } : undefined)}
    >
      <Gate>{children}</Gate>
    </AuthProvider>
  );
}
