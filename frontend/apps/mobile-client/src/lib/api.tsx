import { createLoopClient, unwrap, type LoopClient, type Schemas } from "@loop/api-client";
import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useAuth } from "./auth";
import { config } from "./config";
import { demoFetch, installDemoFetch } from "./demo/server";
import { bindEngagementApi } from "./engagement";
import { useServer } from "./server";

interface ApiState {
  api: LoopClient;
  me: Schemas["User"] | null;
  /** Replaces the cached profile after an edit. */
  setMe: (u: Schemas["User"]) => void;
}
const Ctx = createContext<ApiState | null>(null);

// The demo build answers every call to its pretend server in the app.
if (config.demo) installDemoFetch();

/** The generated core-api client, authenticated with the current user's token. */
export function ApiProvider({ children }: { children: ReactNode }) {
  const { accessToken, signedIn } = useAuth();
  const { server } = useServer();
  const api = useMemo(
    () => createLoopClient({ baseUrl: server.apiBaseUrl, getAccessToken: accessToken, ...(config.demo ? { fetch: demoFetch as typeof fetch } : {}) }),
    [server.apiBaseUrl, accessToken],
  );
  const [me, setMe] = useState<Schemas["User"] | null>(null);
  useEffect(() => {
    bindEngagementApi(signedIn ? api : null);
    if (!signedIn) return setMe(null);
    api.GET("/users/me").then((r) => setMe(unwrap(r))).catch(() => setMe(null));
  }, [api, signedIn]);
  return <Ctx.Provider value={{ api, me, setMe }}>{children}</Ctx.Provider>;
}

export function useApi(): ApiState {
  const v = useContext(Ctx);
  if (!v) throw new Error("useApi outside ApiProvider");
  return v;
}
