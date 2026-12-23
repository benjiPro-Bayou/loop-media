"use client";
import { createLoopClient, unwrap, type LoopClient, type Schemas } from "@loop/api-client";
import { useAuth } from "@loop/auth";
import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { ClosedAccount } from "@/components/ClosedAccount";
import { config } from "./config";

interface ApiState {
  api: LoopClient;
  me: Schemas["User"] | null;
  /** Replaces the cached profile after an edit. */
  setMe: (u: Schemas["User"]) => void;
}
const Ctx = createContext<ApiState | null>(null);

/** The generated core-api client, authenticated with the current user's token. */
export function ApiProvider({ children }: { children: ReactNode }) {
  const { accessToken, user } = useAuth();
  const api = useMemo(() => createLoopClient({ baseUrl: config.apiBaseUrl, getAccessToken: accessToken }), [accessToken]);
  const [me, setMe] = useState<Schemas["User"] | null>(null);
  useEffect(() => {
    if (!user) return;
    api.GET("/users/me").then((r) => setMe(unwrap(r))).catch(() => setMe(null));
  }, [api, user]);
  return (
    <Ctx.Provider value={{ api, me, setMe }}>
      {me?.closure ? <ClosedAccount api={api} me={me} closure={me.closure} onOpen={setMe} /> : children}
    </Ctx.Provider>
  );
}

export function useApi(): ApiState {
  const v = useContext(Ctx);
  if (!v) throw new Error("useApi outside ApiProvider");
  return v;
}
