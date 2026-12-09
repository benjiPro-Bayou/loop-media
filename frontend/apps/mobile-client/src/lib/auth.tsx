import {
  exchangeCodeAsync,
  makeRedirectUri,
  refreshAsync,
  revokeAsync,
  ResponseType,
  TokenResponse,
  useAuthRequest,
  useAutoDiscovery,
} from "expo-auth-session";
import * as SecureStore from "expo-secure-store";
import * as WebBrowser from "expo-web-browser";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Platform } from "react-native";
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

interface AuthState {
  ready: boolean;
  signedIn: boolean;
  signIn: () => Promise<void>;
  signOut: () => Promise<void>;
  /** A valid access token, refreshed when close to expiry. */
  accessToken: () => Promise<string | undefined>;
  error: string | null;
}

const Ctx = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const { server } = useServer();
  const config = server;
  const discovery = useAutoDiscovery(server.oidcIssuer);
  const [request, response, promptAsync] = useAuthRequest(
    {
      clientId: config.oidcClientId,
      redirectUri,
      responseType: ResponseType.Code,
      scopes: ["openid", "profile"],
      usePKCE: true,
    },
    discovery,
  );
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

  // Exchange the authorization code for tokens.
  useEffect(() => {
    if (response?.type === "error") setError(response.error?.message ?? "Sign-in failed");
    if (!discovery || !request || response?.type !== "success" || !response.params.code) return;
    exchangeCodeAsync(
      {
        clientId: config.oidcClientId,
        code: response.params.code,
        redirectUri,
        extraParams: request.codeVerifier ? { code_verifier: request.codeVerifier } : undefined,
      },
      discovery,
    )
      .then((t) => keep(t))
      .catch((e: Error) => setError(e.message));
  }, [discovery, request, response, keep]);

  const accessToken = useCallback(async () => {
    const t = tokens.current;
    if (!t) return undefined;
    if (discovery && t.refreshToken && t.shouldRefresh()) {
      try {
        const next = await t.refreshAsync({ clientId: config.oidcClientId }, discovery);
        await keep(next);
        return next.accessToken;
      } catch {
        await keep(null);
        return undefined;
      }
    }
    return t.accessToken;
  }, [discovery, keep]);

  const signIn = useCallback(async () => {
    setError(null);
    const r = await promptAsync();
    if (r.type === "error") setError(r.error?.message ?? "Sign-in failed");
  }, [promptAsync]);

  const signOut = useCallback(async () => {
    const t = tokens.current;
    await keep(null);
    if (t?.refreshToken && discovery?.revocationEndpoint) {
      await revokeAsync({ clientId: config.oidcClientId, token: t.refreshToken }, discovery).catch(() => undefined);
    }
  }, [discovery, keep]);

  const value = useMemo<AuthState>(
    () => ({ ready: !!discovery && !!request && restored, signedIn, signIn, signOut, accessToken, error }),
    [discovery, request, restored, signedIn, signIn, signOut, accessToken, error],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthState {
  const v = useContext(Ctx);
  if (!v) throw new Error("useAuth outside AuthProvider");
  return v;
}
