import { unwrap, type LoopClient, type Schemas } from "@loop/api-client";
import { useCallback, useEffect, useSyncExternalStore } from "react";
import { useApi } from "./api";

// Account settings stored on the server (ADR 0042): privacy, notification
// switches, content preferences, interests and screen-time limits. One
// copy is shared by every screen; changes show at once and are saved half
// a second after the last tap.
export type Settings = Schemas["Settings"];
export type AccountSettings = Schemas["AccountSettings"];
export type Controls = Schemas["FamilyControls"];

export const DEFAULT_SETTINGS: Settings = {
  privacy: {
    private_account: false, suggest_account: true, comments: "everyone", mentions: "everyone", duet: "everyone", stitch: "everyone",
    downloads: true, direct_messages: "everyone", liked_videos_public: false,
  },
  notifications: { likes: true, comments: true, new_followers: true, mentions: true, direct_messages: true, live: true, quiet_hours: "off", weekly_summary: true },
  content: { restricted_mode: false, keywords: [], topics: {}, languages: [] },
  interests: [],
  wellbeing: { daily_limit_minutes: 0, sleep_reminder: false, break_reminder: false },
};

/** A parent's controls on top of the user's own settings, as the server does. */
export function applyControls(s: Settings, c?: Controls): Settings {
  if (!c) return s;
  const out = copy(s);
  if (c.daily_limit_minutes > 0) out.wellbeing.daily_limit_minutes = c.daily_limit_minutes;
  if (c.restricted_mode) out.content.restricted_mode = true;
  if (c.direct_messages_off) out.privacy.direct_messages = "no_one";
  return out;
}

const copy = <T,>(v: T): T => JSON.parse(JSON.stringify(v)) as T;

interface State {
  account: AccountSettings | null;
  loading: boolean;
  failed: boolean;
  saving: boolean;
}
let state: State = { account: null, loading: false, failed: false, saving: false };
let boundApi: LoopClient | null = null;
let timer: ReturnType<typeof setTimeout> | undefined;
const subs = new Set<() => void>();
function set(next: Partial<State>) {
  state = { ...state, ...next };
  subs.forEach((f) => f());
}

function load(api: LoopClient) {
  boundApi = api;
  set({ loading: true, failed: false });
  api
    .GET("/settings")
    .then(unwrap)
    .then((account) => boundApi === api && set({ account, loading: false }))
    .catch(() => boundApi === api && set({ loading: false, failed: true }));
}

function save(api: LoopClient) {
  clearTimeout(timer);
  timer = setTimeout(() => {
    const body = state.account?.settings;
    if (!body) return;
    set({ saving: true });
    api
      .PUT("/settings", { body })
      .then(unwrap)
      .then((account) => set({ account, saving: false, failed: false }))
      .catch(() => set({ saving: false, failed: true }));
  }, 500);
}

export interface UseSettings {
  /** The user's own choices (defaults until loaded). */
  settings: Settings;
  /** What applies, with a parent's controls on top. */
  effective: Settings;
  /** Set when a parent manages this account. */
  controls?: Controls;
  managedBy?: string;
  loaded: boolean;
  failed: boolean;
  update: (change: (s: Settings) => void) => void;
  reload: () => void;
}

export function useSettings(): UseSettings {
  const { api } = useApi();
  useEffect(() => {
    if (boundApi !== api) load(api);
  }, [api]);
  const s = useSyncExternalStore(
    (f) => {
      subs.add(f);
      return () => subs.delete(f);
    },
    () => state,
  );
  const update = useCallback(
    (change: (s: Settings) => void) => {
      const cur = state.account ?? { settings: DEFAULT_SETTINGS, effective: DEFAULT_SETTINGS };
      const next = copy(cur.settings);
      change(next);
      set({ account: { ...cur, settings: next, effective: applyControls(next, cur.controls) } });
      save(api);
    },
    [api],
  );
  const reload = useCallback(() => load(api), [api]);
  const account = s.account;
  return {
    settings: account?.settings ?? DEFAULT_SETTINGS,
    effective: account?.effective ?? DEFAULT_SETTINGS,
    controls: account?.controls,
    managedBy: account?.managed_by,
    loaded: !!account,
    failed: s.failed,
    update,
    reload,
  };
}

/** Labels for audience values, in the order the design cycles them. */
export const AUDIENCE: Record<string, string> = {
  everyone: "Everyone",
  friends: "Friends",
  followers: "Followers",
  only_me: "Only me",
  no_one: "No one",
};
