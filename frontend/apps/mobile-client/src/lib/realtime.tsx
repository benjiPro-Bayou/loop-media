import { openEventStream, type LoopEvent } from "@loop/api-client";
import { fetch as expoFetch } from "expo/fetch";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { AppState } from "react-native";
import { useAuth } from "./auth";
import { config } from "./config";
import { useServer } from "./server";

// Live events (ADR 0032): one Server-Sent Events stream from core-api while
// the app is in the foreground and signed in. Events carry IDs only; screens
// re-read through the API when one arrives. No Firebase: when the app is in
// the background, nothing is delivered, and the next "ready" event (sent
// when the stream reopens) tells every screen to re-read.

type Listener = (e: LoopEvent) => void;

interface Realtime {
  /** True while the stream is open; screens poll slowly then. */
  connected: boolean;
  subscribe: (fn: Listener) => () => void;
}

const Ctx = createContext<Realtime>({ connected: false, subscribe: () => () => undefined });

export function RealtimeProvider({ children }: { children: ReactNode }) {
  const { signedIn, accessToken } = useAuth();
  const { server } = useServer();
  const listeners = useRef(new Set<Listener>());
  const [connected, setConnected] = useState(false);
  const [active, setActive] = useState(AppState.currentState !== "background");

  useEffect(() => {
    const sub = AppState.addEventListener("change", (s) => setActive(s === "active"));
    return () => sub.remove();
  }, []);

  useEffect(() => {
    // The demo has no event stream; screens poll the demo data instead.
    if (!signedIn || !active || config.demo) return;
    const stop = openEventStream({
      baseUrl: server.apiBaseUrl,
      getAccessToken: accessToken,
      // React Native's built-in fetch cannot stream a response body.
      fetch: expoFetch as unknown as typeof globalThis.fetch,
      onEvent: (e) => listeners.current.forEach((fn) => fn(e)),
      onStatus: setConnected,
    });
    return () => {
      stop();
      setConnected(false);
    };
  }, [signedIn, active, server.apiBaseUrl, accessToken]);

  const subscribe = useCallback((fn: Listener) => {
    listeners.current.add(fn);
    return () => {
      listeners.current.delete(fn);
    };
  }, []);
  const value = useMemo<Realtime>(() => ({ connected, subscribe }), [connected, subscribe]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useRealtime(): Realtime {
  return useContext(Ctx);
}

/** Calls fn for each live event while mounted. */
export function useLiveEvents(fn: Listener, enabled = true): void {
  const { subscribe } = useRealtime();
  const ref = useRef(fn);
  ref.current = fn;
  useEffect(() => (enabled ? subscribe((e) => ref.current(e)) : undefined), [subscribe, enabled]);
}
