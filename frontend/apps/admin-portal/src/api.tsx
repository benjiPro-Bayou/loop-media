import { createLoopClient, type LoopClient } from "@loop/api-client";
import { useAuth } from "@loop/auth";
import { createContext, useContext, useMemo, type ReactNode } from "react";

const Ctx = createContext<LoopClient | null>(null);

export function ApiProvider({ baseUrl, children }: { baseUrl: string; children: ReactNode }) {
  const { accessToken } = useAuth();
  const api = useMemo(() => createLoopClient({ baseUrl, getAccessToken: accessToken }), [baseUrl, accessToken]);
  return <Ctx.Provider value={api}>{children}</Ctx.Provider>;
}

export function useApi(): LoopClient {
  const v = useContext(Ctx);
  if (!v) throw new Error("useApi outside ApiProvider");
  return v;
}
