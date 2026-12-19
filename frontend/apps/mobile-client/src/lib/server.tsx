import * as SecureStore from "expo-secure-store";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { Platform } from "react-native";
import { config } from "./config";
import { DEMO_ORIGIN } from "./demo/server";

// Which Loop server the app talks to. A build carries a default (app.json
// "extra" or EXPO_PUBLIC_* variables); testers can point an installed APK at
// another server, for example a laptop on the same Wi-Fi running the Compose
// stack with LOOP_PUBLIC_URL=http://<laptop-ip>:8080. Everything else is
// derived from the origin: the API at /v1 and Keycloak at /auth/realms/loop.
const KEY = "loop.server_origin";

export interface Server {
  origin: string;
  apiBaseUrl: string;
  oidcIssuer: string;
  oidcClientId: string;
}

/** Returns the origin ("http://host:port") of a URL the user typed, or null. */
export function parseOrigin(input: string): string | null {
  const raw = input.trim();
  if (!raw) return null;
  try {
    const u = new URL(/^https?:\/\//i.test(raw) ? raw : `http://${raw}`);
    if (u.protocol !== "http:" && u.protocol !== "https:") return null;
    if (!u.hostname || u.username || u.password) return null;
    return u.origin;
  } catch {
    return null;
  }
}

export function serverFor(origin: string): Server {
  return { origin, apiBaseUrl: `${origin}/v1`, oidcIssuer: `${origin}/auth/realms/loop`, oidcClientId: config.oidcClientId };
}

const defaultOrigin = config.demo ? DEMO_ORIGIN : (parseOrigin(config.apiBaseUrl) ?? "http://localhost:8080");

const store = {
  get: async () => (Platform.OS === "web" ? globalThis.localStorage?.getItem(KEY) ?? null : SecureStore.getItemAsync(KEY)),
  set: async (v: string) => (Platform.OS === "web" ? globalThis.localStorage?.setItem(KEY, v) : SecureStore.setItemAsync(KEY, v)),
};

interface ServerState {
  server: Server;
  loaded: boolean;
  isDefault: boolean;
  setOrigin: (origin: string) => Promise<void>;
}
const Ctx = createContext<ServerState | null>(null);

export function ServerProvider({ children }: { children: ReactNode }) {
  const [origin, setOriginState] = useState(defaultOrigin);
  const [loaded, setLoaded] = useState(false);
  useEffect(() => {
    if (config.demo) return setLoaded(true); // the demo never talks to a server
    store
      .get()
      .then((saved) => {
        const o = saved ? parseOrigin(saved) : null;
        if (o) setOriginState(o);
      })
      .catch(() => undefined)
      .finally(() => setLoaded(true));
  }, []);
  const setOrigin = useCallback(async (o: string) => {
    await store.set(o);
    setOriginState(o);
  }, []);
  const value = useMemo(
    () => ({ server: serverFor(origin), loaded, isDefault: origin === defaultOrigin, setOrigin }),
    [origin, loaded, setOrigin],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useServer(): ServerState {
  const v = useContext(Ctx);
  if (!v) throw new Error("useServer outside ServerProvider");
  return v;
}
