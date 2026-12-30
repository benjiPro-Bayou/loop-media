import {
  AuthRequest,
  exchangeCodeAsync,
  makeRedirectUri,
  refreshAsync,
  revokeAsync,
  ResponseType,
  TokenResponse,
  useAutoDiscovery,
} from "expo-auth-session";
import * as SecureStore from "expo-secure-store";
import * as WebBrowser from "expo-web-browser";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Platform } from "react-native";
import { config as appConfig } from "./config";
import { useServer } from "./server";

// Finishes the sign-in popup on web; no effect on native.
WebBrowser.maybeCompleteAuthSession();

// OIDC authorization code flow with PKCE against Keycloak (public client,
// no secret). The access token lives in memory only. On iOS and Android
// the refresh token goes to the OS keystore (SecureStore) so the user stays
// signed in; on web nothing is persisted.
const REFRESH_KEY = "loop.refresh_token";
const persist = Platform.OS !== "web";

export const redirectUri = makeRedirectUri({ scheme: "loop", path: "auth/callback" });

export interface SignInOptions {
  /** Open Keycloak's registration form instead of the sign-in form. */
  register?: boolean;
  /** Pre-fills the username or email field. */
  loginHint?: string;
  /** Goes straight to an identity provider (for example "google"), if the realm has it. */
  idpHint?: string;
  /** Opens one of Keycloak's account pages after sign-in (for example UPDATE_PASSWORD). */
  action?: string;
}
export type ActionStatus = "success" | "cancelled" | "error";

/** Whose token it is, without checking it (the API does that). */
function subject(accessToken: string): string | undefined {
  try {
    return (JSON.parse(atob(accessToken.split(".")[1]!.replace(/-/g, "+").replace(/_/g, "/"))) as { sub?: string }).sub;
  } catch {
    return undefined;
  }
}

interface AuthState {
  ready: boolean;
  signedIn: boolean;
  signIn: (opts?: SignInOptions) => Promise<void>;
  signOut: () => Promise<void>;
  /**
   * Changes the password on Keycloak's own page, or sets the first one for
   * people who signed up with a phone number or Google. The app gets a new
   * session back, because the change can sign out every other one.
   */
  changePassword: (username?: string) => Promise<ActionStatus>;
  /** A valid access token, refreshed when close to expiry. */
  accessToken: () => Promise<string | undefined>;
  error: string | null;
}

const Ctx = createContext<AuthState | null>(null);

/** Keycloak sign-in, or the demo build's pretend sign-in. */
export const AuthProvider = appConfig.demo ? DemoAuthProvider : KeycloakAuthProvider;

// Demo build (no server): every sign-in button signs in at once as the
// sample user "loop.tester". Stays signed in until Log out.
const DEMO_KEY = "loop.demo_signed_in";
function DemoAuthProvider({ children }: { children: ReactNode }) {
  const [signedIn, setSignedIn] = useState(false);
  const [ready, setReady] = useState(false);
  const remember = useCallback(async (on: boolean) => {
    setSignedIn(on);
    if (!persist) return;
    if (on) await SecureStore.setItemAsync(DEMO_KEY, "1");
    else await SecureStore.deleteItemAsync(DEMO_KEY);
  }, []);
  useEffect(() => {
    if (!persist) return setReady(true);
    SecureStore.getItemAsync(DEMO_KEY)
      .then((v) => setSignedIn(v === "1"))
      .catch(() => undefined)
      .finally(() => setReady(true));
  }, []);
  const value = useMemo<AuthState>(
    () => ({
      ready,
      signedIn,
      signIn: () => remember(true),
      signOut: () => remember(false),
      changePassword: async () => "success", // there is no password to change
      accessToken: async () => (signedIn ? "demo" : undefined),
      error: null,
    }),
    [ready, signedIn, remember],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

function KeycloakAuthProvider({ children }: { children: ReactNode }) {
  const { server } = useServer();
  const config = server;
  const discovery = useAutoDiscovery(server.oidcIssuer);
  const tokens = useRef<TokenResponse | null>(null);
  const [signedIn, setSignedIn] = useState(false);
  const [restored, setRestored] = useState(!persist);
  const [error, setError] = useState<string | null>(null);

  const keep = useCallback(async (t: TokenResponse | null) => {
    tokens.current = t;
    setSignedIn(!!t);
    if (!persist) return;
    if (t?.refreshToken) await SecureStore.setItemAsync(REFRESH_KEY, t.refreshToken);
    else await SecureStore.deleteItemAsync(REFRESH_KEY);
  }, []);

  // Restore a session from the keystore on native.
  useEffect(() => {
    if (!persist || !discovery || restored) return;
    void (async () => {
      try {
        const refreshToken = await SecureStore.getItemAsync(REFRESH_KEY);
        if (refreshToken) await keep(await refreshAsync({ clientId: config.oidcClientId, refreshToken }, discovery));
      } catch {
        await keep(null);
      } finally {
        setRestored(true);
      }
    })();
  }, [discovery, keep, restored]);

  // Keycloak refresh tokens work once (rotation), so concurrent requests
  // must share one refresh: a second refresh with the same token fails and
  // would sign the user out. Refresh only when the access token has under
  // 30 seconds left; the library's default margin (10 minutes) is longer
  // than Keycloak's 10-minute tokens and would refresh on every request.
  const refreshing = useRef<Promise<string | undefined> | null>(null);
  const accessToken = useCallback(async () => {
    const t = tokens.current;
    if (!t) return undefined;
    if (!discovery || !t.refreshToken || TokenResponse.isTokenFresh(t, -30)) return t.accessToken;
    refreshing.current ??= (async () => {
      try {
        const next = await t.refreshAsync({ clientId: config.oidcClientId }, discovery);
        await keep(next);
        return next.accessToken;
      } catch {
        // Another refresh may have rotated the token first; only sign out
        // if the session we tried to refresh is still the current one.
        if (tokens.current === t) await keep(null);
        return tokens.current?.accessToken;
      } finally {
        refreshing.current = null;
      }
    })();
    return refreshing.current;
  }, [discovery, keep]);

  // Authorization code flow with PKCE. A fresh request per attempt so each
  // can carry its own hints (registration, prefilled email, provider). The
  // common ones are prepared ahead so the web popup opens straight from the
  // tap (browsers block popups opened after a delay).
  const prepared = useRef(new Map<string, AuthRequest>());
  const build = useCallback(
    (opts: SignInOptions) => {
      const extraParams: Record<string, string> = {};
      if (opts.register) extraParams.prompt = "create";
      if (opts.loginHint) extraParams.login_hint = opts.loginHint;
      if (opts.idpHint) extraParams.kc_idp_hint = opts.idpHint;
      if (opts.action) extraParams.kc_action = opts.action;
      return new AuthRequest({
        clientId: config.oidcClientId,
        redirectUri,
        responseType: ResponseType.Code,
        scopes: ["openid", "profile"],
        usePKCE: true,
        extraParams,
      });
    },
    [config.oidcClientId],
  );
  const prepare = useCallback(
    (opts: SignInOptions) => {
      if (!discovery) return;
      const req = build(opts);
      void req.makeAuthUrlAsync(discovery).then(() => prepared.current.set(JSON.stringify(opts), req));
    },
    [build, discovery],
  );
  useEffect(() => {
    prepared.current.clear();
    prepare({});
    prepare({ register: true });
  }, [prepare]);

  // Runs one authorization request; undefined when the user closed the page.
  const authorize = useCallback(
    async (opts: SignInOptions): Promise<{ token: TokenResponse; params: Record<string, string> } | undefined> => {
      if (!discovery) return;
      const key = JSON.stringify(opts);
      const request = prepared.current.get(key) ?? build(opts);
      prepared.current.delete(key);
      const r = await request.promptAsync(discovery);
      if (r.type === "error") throw new Error(r.error?.message ?? "Sign-in failed");
      if (r.type !== "success" || !r.params.code) return;
      const token = await exchangeCodeAsync(
        {
          clientId: config.oidcClientId,
          code: r.params.code,
          redirectUri,
          extraParams: request.codeVerifier ? { code_verifier: request.codeVerifier } : undefined,
        },
        discovery,
      );
      return { token, params: r.params };
    },
    [discovery, build, config.oidcClientId],
  );

  const signIn = useCallback(
    async (opts: SignInOptions = {}) => {
      setError(null);
      const key = JSON.stringify(opts);
      try {
        const r = await authorize(opts);
        if (r) await keep(r.token);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        if (key === "{}" || key === '{"register":true}') prepare(opts);
      }
    },
    [authorize, keep, prepare],
  );

  const changePassword = useCallback(
    async (username?: string): Promise<ActionStatus> => {
      const before = tokens.current && subject(tokens.current.accessToken);
      try {
        const r = await authorize({ action: "UPDATE_PASSWORD", ...(username ? { loginHint: username } : {}) });
        if (!r) return "cancelled";
        // The browser may have been signed in as someone else: that must
        // not switch the app to their account.
        if (!before || subject(r.token.accessToken) !== before) {
          if (r.token.refreshToken && discovery?.revocationEndpoint) await revokeAsync({ clientId: config.oidcClientId, token: r.token.refreshToken }, discovery).catch(() => undefined);
          return "error";
        }
        await keep(r.token);
        const s = r.params.kc_action_status;
        return s === "success" || s === "cancelled" ? s : "error";
      } catch {
        return "error";
      }
    },
    [authorize, keep, discovery, config.oidcClientId],
  );

  const signOut = useCallback(async () => {
    const t = tokens.current;
    await keep(null);
    if (t?.refreshToken && discovery?.revocationEndpoint) {
      await revokeAsync({ clientId: config.oidcClientId, token: t.refreshToken }, discovery).catch(() => undefined);
    }
  }, [discovery, keep]);

  const value = useMemo<AuthState>(
    () => ({ ready: !!discovery && restored, signedIn, signIn, signOut, changePassword, accessToken, error }),
    [discovery, restored, signedIn, signIn, signOut, changePassword, accessToken, error],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthState {
  const v = useContext(Ctx);
  if (!v) throw new Error("useAuth outside AuthProvider");
  return v;
}
