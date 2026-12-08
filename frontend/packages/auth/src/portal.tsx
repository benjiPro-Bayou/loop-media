// Sign-in wrapper shared by the staff portals (static single-page apps).
// Settings come from /config.json at runtime, so one image serves every
// environment; the file holds public values only (URLs and client IDs).
import { useState, type ReactNode } from "react";
import { AuthProvider, createUserManager, rolesOf, useAuth } from "./index";

export interface PortalConfig {
  apiBaseUrl: string;
  oidcAuthority: string;
  oidcClientId: string;
}

export async function loadPortalConfig(defaults: PortalConfig): Promise<PortalConfig> {
  try {
    const res = await fetch("/config.json", { cache: "no-store" });
    if (!res.ok) return defaults;
    const c = (await res.json()) as Partial<PortalConfig>;
    return { ...defaults, ...c };
  } catch {
    return defaults;
  }
}

function Gate({ role, children }: { role: string; children: ReactNode }) {
  const { ready, user } = useAuth();
  if (!ready || !user) return <div className="op-empty" aria-busy="true">Signing you in…</div>;
  // Display check only: core-api enforces the role and step-up on every call.
  if (!rolesOf(user).includes(role)) {
    return (
      <div className="op-empty" role="alert">
        This portal needs the {role} role. Ask an administrator for access.
      </div>
    );
  }
  return <>{children}</>;
}

/** Signs staff in with step-up MFA (acr "mfa") and checks their role. */
export function PortalAuth({ config, role, children }: { config: PortalConfig; role: string; children: ReactNode }) {
  const [manager] = useState(() =>
    createUserManager({
      authority: config.oidcAuthority,
      clientId: config.oidcClientId,
      redirectUri: `${window.location.origin}/`,
      postLogoutRedirectUri: `${window.location.origin}/`,
      acrValues: "mfa",
    }),
  );
  return (
    <AuthProvider manager={manager}>
      <Gate role={role}>{children}</Gate>
    </AuthProvider>
  );
}
