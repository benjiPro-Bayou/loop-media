// Browser sign-in for Loop apps: OIDC authorization code flow with PKCE
// against Keycloak (realm "loop"). Tokens are kept in memory only, never
// in localStorage or sessionStorage, so script injection cannot read them
// from storage; a reload signs in again through Keycloak's SSO session.
import { InMemoryWebStorage, UserManager, WebStorageStateStore, type User } from "oidc-client-ts";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";

export interface AuthConfig {
  /** Issuer, e.g. http://localhost:8080/auth/realms/loop */
  authority: string;
  clientId: string;
  /** Absolute URL of this app's callback route. */
  redirectUri: string;
  postLogoutRedirectUri: string;
  /** Ask Keycloak for step-up (OTP) at sign-in, as staff portals do. */
  acrValues?: string;
}

export function createUserManager(cfg: AuthConfig): UserManager {
  return new UserManager({
    authority: cfg.authority,
    client_id: cfg.clientId,
    redirect_uri: cfg.redirectUri,
    post_logout_redirect_uri: cfg.postLogoutRedirectUri,
    response_type: "code",
    scope: "openid profile email",
    acr_values: cfg.acrValues,
    userStore: new WebStorageStateStore({ store: new InMemoryWebStorage() }),
    automaticSilentRenew: true,
    monitorSession: false,
  });
}

// Where to go back to when the answer from Keycloak could not be used, and
// how often that happened in a row. Neither is secret.
const RETURN_KEY = "loop.signin.return";
const TRIES_KEY = "loop.signin.tries";
const RETRY_MS = 1500;

/** Roles from the access token's realm_access claim (display only; the API enforces). */
export function rolesOf(user: User | null): string[] {
  const token = user?.access_token;
  if (!token) return [];
  try {
    const payload = JSON.parse(atob(token.split(".")[1]!.replace(/-/g, "+").replace(/_/g, "/"))) as { realm_access?: { roles?: string[] } };
    return payload.realm_access?.roles ?? [];
  } catch {
    return [];
  }
}

/** Keycloak's own pages an app can send the user to (application initiated actions). */
export type AccountAction = "UPDATE_PASSWORD" | "UPDATE_EMAIL" | "CONFIGURE_TOTP" | "webauthn-register-passwordless";
/** How the last one ended, once the user is back. */
export interface AccountActionResult {
  action: string;
  status: "success" | "cancelled" | "error";
}

interface AuthState {
  ready: boolean;
  /** Sign-in did not work, also after another try: offer signIn again. */
  failed: boolean;
  user: User | null;
  accessToken: () => string | undefined;
  signIn: (returnTo?: string) => Promise<void>;
  signOut: () => Promise<void>;
  /**
   * Opens one of Keycloak's account pages, for example to change the
   * password, and comes back to this page signed in. Loop never sees the
   * password. The result is in accountResult.
   */
  accountAction: (action: AccountAction) => Promise<void>;
  accountResult: AccountActionResult | null;
}

const Ctx = createContext<AuthState | null>(null);

/**
 * Provides the signed-in user. When `required` is set, a visitor without a
 * session is sent to Keycloak straight away.
 */
export function AuthProvider({
  manager,
  required = true,
  onReturn,
  extraParams,
  children,
}: {
  manager: UserManager;
  required?: boolean;
  /** Extra authorization request parameters for the automatic sign-in, e.g. { prompt: "create" } to open registration. */
  extraParams?: () => Record<string, string> | undefined;
  /** Called after sign-in with the path the user started from (use the app's router). */
  onReturn?: (path: string) => void;
  children: ReactNode;
}) {
  const [user, setUser] = useState<User | null>(null);
  const [ready, setReady] = useState(false);
  const [failed, setFailed] = useState(false);
  const [accountResult, setAccountResult] = useState<AccountActionResult | null>(null);

  useEffect(() => {
    let live = true;
    const onLoaded = (u: User) => {
      if (live) setUser(u);
    };
    const onUnloaded = () => {
      if (live) setUser(null);
    };
    manager.events.addUserLoaded(onLoaded);
    manager.events.addUserUnloaded(onUnloaded);
    (async () => {
      const params = new URLSearchParams(window.location.search);
      if (params.has("code") && params.has("state")) {
        const u = await manager.signinRedirectCallback();
        sessionStorage.removeItem(TRIES_KEY);
        const status = params.get("kc_action_status");
        const action = params.get("kc_action");
        if (live && status) setAccountResult({ action: action ?? "", status: status === "success" || status === "cancelled" ? status : "error" });
        const back = typeof u.state === "string" && u.state.startsWith("/") ? u.state : "/";
        if (onReturn) onReturn(back);
        else window.history.replaceState(null, "", back);
        if (live) setUser(u);
      } else {
        const u = await manager.getUser();
        if (u && !u.expired) {
          if (live) setUser(u);
        } else if (required) {
          const extraQueryParams = extraParams?.();
          const here = window.location.pathname + window.location.search;
          sessionStorage.setItem(RETURN_KEY, here);
          await manager.signinRedirect({ state: here, ...(extraQueryParams ? { extraQueryParams } : {}) });
          return;
        }
      }
      if (live) setReady(true);
    })().catch(async () => {
      // The server was busy or restarting, or an old link was opened. Try
      // once more on our own, then leave it to the person.
      if (required && live && !sessionStorage.getItem(TRIES_KEY)) {
        sessionStorage.setItem(TRIES_KEY, "1");
        await new Promise((r) => setTimeout(r, RETRY_MS));
        if (!live) return;
        try {
          return await manager.signinRedirect({ state: sessionStorage.getItem(RETURN_KEY) ?? "/" });
        } catch {
          // Still not reachable.
        }
      }
      sessionStorage.removeItem(TRIES_KEY);
      if (live) {
        setFailed(true);
        setReady(true);
      }
    });
    return () => {
      live = false;
      manager.events.removeUserLoaded(onLoaded);
      manager.events.removeUserUnloaded(onUnloaded);
    };
    // onReturn is read once, at sign-in.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [manager, required]);

  const accessToken = useCallback(() => user?.access_token, [user]);
  const signIn = useCallback((returnTo?: string) => manager.signinRedirect({ state: returnTo ?? window.location.pathname }), [manager]);
  const signOut = useCallback(() => manager.signoutRedirect(), [manager]);
  const accountAction = useCallback(
    (action: AccountAction) => {
      const username = user?.profile.preferred_username;
      return manager.signinRedirect({
        state: window.location.pathname + window.location.search,
        extraQueryParams: { kc_action: action },
        ...(username ? { login_hint: username } : {}),
      });
    },
    [manager, user],
  );
  const value = useMemo(
    () => ({ ready, failed, user, accessToken, signIn, signOut, accountAction, accountResult }),
    [ready, failed, user, accessToken, signIn, signOut, accountAction, accountResult],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthState {
  const v = useContext(Ctx);
  if (!v) throw new Error("useAuth outside AuthProvider");
  return v;
}

export type { User };
