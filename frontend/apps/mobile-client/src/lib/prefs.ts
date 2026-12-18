import * as SecureStore from "expo-secure-store";
import { useCallback, useEffect, useState } from "react";
import { Platform } from "react-native";

// Settings kept on this device until their API exists (preferences
// service). Values are small JSON documents; nothing secret goes here.
const PREFIX = "loop.pref.";
const listeners = new Map<string, Set<(v: unknown) => void>>();

export async function read<T>(key: string): Promise<T | undefined> {
  const k = PREFIX + key.replace(/[^A-Za-z0-9._-]/g, "_");
  const raw = Platform.OS === "web" ? globalThis.localStorage?.getItem(k) : await SecureStore.getItemAsync(k);
  if (raw == null) return undefined;
  try {
    return JSON.parse(raw) as T;
  } catch {
    return undefined;
  }
}

export async function write(key: string, value: unknown): Promise<void> {
  const k = PREFIX + key.replace(/[^A-Za-z0-9._-]/g, "_");
  const raw = JSON.stringify(value);
  if (Platform.OS === "web") globalThis.localStorage?.setItem(k, raw);
  else await SecureStore.setItemAsync(k, raw);
}

/** useState that survives restarts and is shared by every screen using the key. */
export function usePref<T>(key: string, initial: T): [T, (v: T) => void] {
  const [value, setValue] = useState<T>(initial);
  useEffect(() => {
    let live = true;
    void read<T>(key).then((v) => live && v !== undefined && setValue(v));
    const set = listeners.get(key) ?? new Set();
    const fn = (v: unknown) => setValue(v as T);
    set.add(fn);
    listeners.set(key, set);
    return () => {
      live = false;
      set.delete(fn);
    };
  }, [key]);
  const update = useCallback(
    (v: T) => {
      listeners.get(key)?.forEach((fn) => fn(v));
      void write(key, v);
    },
    [key],
  );
  return [value, update];
}
