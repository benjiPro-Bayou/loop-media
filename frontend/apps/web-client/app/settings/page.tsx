"use client";
import { unwrap, type Schemas } from "@loop/api-client";
import { useAuth } from "@loop/auth";
import { Button, Icon, ProblemNotice, Toggle } from "@loop/ui";
import Link from "next/link";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { AppShell } from "@/components/AppShell";
import { BlockedAccounts } from "@/components/People";

// For You video languages (ADR 0056), in their own script.
const VIDEO_LANGUAGES = [["am", "አማርኛ"], ["en", "English"], ["om", "Afaan Oromoo"], ["ti", "ትግርኛ"], ["so", "Soomaali"]] as const;
import { useApi } from "@/lib/api";

// Settings (phone screen 19 and its pages on the web): account, privacy,
// notifications, content preferences and screen time. Everything is stored
// on the server (ADR 0042), so the phone and the web show the same
// choices. Changes save on their own a moment after the last edit.
type Settings = Schemas["Settings"];
type Audience = Schemas["Audience"];
const SECTIONS = ["Account", "Privacy", "Notifications", "Content", "Screen time"] as const;
type Section = (typeof SECTIONS)[number];
const AUDIENCE_LABEL: Record<Audience, string> = { everyone: "Everyone", followers: "Followers", friends: "Friends", no_one: "No one", only_me: "Only me" };
const LIMITS = [0, 30, 45, 60, 90, 120] as const;

function Row({ label, sub, children }: { label: string; sub?: string; children: ReactNode }) {
  return (
    <div className="settings-row">
      <span>
        {label}
        {sub ? <div className="muted small">{sub}</div> : null}
      </span>
      {children}
    </div>
  );
}

function Choice<T extends string>({ label, value, options, onChange, names }: { label: string; value: T; options: readonly T[]; onChange: (v: T) => void; names?: Record<string, string> }) {
  return (
    <Row label={label}>
      <select aria-label={label} value={value} onChange={(e) => onChange(e.target.value as T)}>
        {options.map((o) => (
          <option key={o} value={o}>
            {names?.[o] ?? o}
          </option>
        ))}
      </select>
    </Row>
  );
}

function minutes(s: number): string {
  const m = Math.round(s / 60);
  return m >= 60 ? `${Math.floor(m / 60)} h ${m % 60} min` : `${m} min`;
}

/** Everything Loop keeps about the user, as a file (ADR 0066). */
function DownloadData() {
  const { api } = useApi();
  const [state, setState] = useState<"idle" | "busy" | "error">("idle");
  async function download() {
    setState("busy");
    try {
      const all = unwrap(await api.GET("/users/me/export"));
      const url = URL.createObjectURL(new Blob([JSON.stringify(all, null, 2)], { type: "application/json" }));
      const a = document.createElement("a");
      a.href = url;
      a.download = "loop-data.json";
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 10_000);
      setState("idle");
    } catch {
      setState("error");
    }
  }
  return (
    <Row label="Download your data" sub={state === "error" ? "That didn’t work. Please try again." : "Everything Loop keeps about you, as a file. Videos are not in it."}>
      <Button disabled={state === "busy"} onClick={() => void download()}>
        {state === "busy" ? "Collecting…" : "Download"}
      </Button>
    </Row>
  );
}

export default function SettingsPage() {
  const { api, me } = useApi();
  const { signOut, accountAction, accountResult } = useAuth();
  const [section, setSection] = useState<Section>("Account");
  const [account, setAccount] = useState<Schemas["AccountSettings"] | null>(null);
  const [s, setS] = useState<Settings | null>(null);
  const [usage, setUsage] = useState<Schemas["ScreenTime"] | null>(null);
  const [error, setError] = useState<Error | null>(null);
  const [saved, setSaved] = useState<"idle" | "saving" | "saved">("idle");
  const [keyword, setKeyword] = useState("");
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    api
      .GET("/settings")
      .then((r) => {
        const a = unwrap(r);
        setAccount(a);
        setS(a.settings);
      })
      .catch((e: Error) => setError(e));
  }, [api]);
  useEffect(() => {
    if (section !== "Screen time") return;
    api
      .GET("/wellbeing/usage")
      .then((r) => setUsage(unwrap(r)))
      .catch(() => setUsage(null));
  }, [api, section]);

  function change(next: Settings) {
    setS(next);
    setSaved("saving");
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      api
        .PUT("/settings", { body: next })
        .then((r) => {
          const a = unwrap(r);
          setAccount(a);
          setSaved("saved");
        })
        .catch((e: Error) => {
          setError(e);
          setSaved("idle");
        });
    }, 600);
  }
  const set = <K extends keyof Settings>(k: K, v: Partial<Settings[K]>) => s && change({ ...s, [k]: { ...(s[k] as object), ...v } } as Settings);

  return (
    <AppShell>
      <div className="page">
        <div className="row between">
          <h1 className="page-h1">Settings</h1>
          <span className="muted small" role="status">
            {saved === "saving" ? "Saving…" : saved === "saved" ? "Saved" : ""}
          </span>
        </div>
        {error ? <ProblemNotice title="Settings not saved" detail={error.message} /> : null}
        {accountResult?.action === "UPDATE_PASSWORD" && accountResult.status === "success" ? (
          <p className="sc-banner" role="status">
            <Icon name="check_circle" size={18} /> Your password was changed.
          </p>
        ) : null}
        {accountResult?.action === "UPDATE_PASSWORD" && accountResult.status === "error" ? <ProblemNotice title="Your password was not changed" detail="Please try again." /> : null}
        {account?.managed_by ? (
          <p className="sc-banner">
            <Icon name="family_restroom" size={18} /> A parent manages some of these settings through Family pairing.
          </p>
        ) : null}
        <div className="settings">
          <nav className="settings-nav" aria-label="Settings sections">
            {SECTIONS.map((x) => (
              <button key={x} type="button" aria-current={section === x ? "true" : undefined} onClick={() => setSection(x)}>
                {x}
              </button>
            ))}
          </nav>
          {s ? (
            <section aria-label={section} className="settings-group">
              {section === "Account" ? (
                <>
                  <Row label="Name" sub={me ? `@${me.handle}` : undefined}>
                    <Link href={me ? `/u/${me.id}` : "/"} className="lp-btn">
                      Edit profile
                    </Link>
                  </Row>
                  <Row label="Coins" sub="Balance, coin packs and history">
                    <Link href="/coins" className="lp-btn">
                      Open
                    </Link>
                  </Row>
                  <Row label="Password" sub="Change it, or set one if you signed up with your phone or Google">
                    <Button onClick={() => void accountAction("UPDATE_PASSWORD")}>Change password</Button>
                  </Row>
                  <Row label="Help center" sub="Answers to common questions">
                    <Link href="/help" className="lp-btn">
                      Open
                    </Link>
                  </Row>
                  <Row label="Sign out" sub="Signs you out of Loop on this browser">
                    <Button onClick={() => void signOut()}>Sign out</Button>
                  </Row>
                  <DownloadData />
                  <Row label="Deactivate account" sub="Hide it until you come back">
                    <Link href="/settings/close?kind=deactivated" className="lp-btn">
                      Deactivate
                    </Link>
                  </Row>
                  <Row label="Delete account" sub="You have 30 days to change your mind">
                    <Link href="/settings/close?kind=deletion" className="lp-btn">
                      Delete account
                    </Link>
                  </Row>
                </>
              ) : null}
              {section === "Privacy" ? (
                <>
                  <Row label="Private account" sub="You approve who follows you, and only they see your videos">
                    <Toggle checked={s.privacy.private_account} onChange={(v) => set("privacy", { private_account: v })} label="Private account" />
                  </Row>
                  {s.privacy.private_account ? (
                    <Row label="Follow requests" sub="People who want to follow you">
                      <Link href="/follow-requests" className="lp-btn">
                        Open
                      </Link>
                    </Row>
                  ) : null}
                  <Row label="Suggest your account to others">
                    <Toggle checked={s.privacy.suggest_account} onChange={(v) => set("privacy", { suggest_account: v })} label="Suggest your account to others" />
                  </Row>
                  <Choice label="Who can comment" value={s.privacy.comments} options={["everyone", "followers", "friends", "no_one"] as const} names={AUDIENCE_LABEL} onChange={(v) => set("privacy", { comments: v })} />
                  <Choice label="Who can mention you" value={s.privacy.mentions} options={["everyone", "friends", "no_one"] as const} names={AUDIENCE_LABEL} onChange={(v) => set("privacy", { mentions: v })} />
                  <Choice label="Who can Duet" value={s.privacy.duet} options={["everyone", "followers", "friends", "only_me"] as const} names={AUDIENCE_LABEL} onChange={(v) => set("privacy", { duet: v })} />
                  <Choice label="Who can Stitch" value={s.privacy.stitch} options={["everyone", "followers", "friends", "only_me"] as const} names={AUDIENCE_LABEL} onChange={(v) => set("privacy", { stitch: v })} />
                  <Choice label="Who can message you" value={s.privacy.direct_messages} options={["everyone", "friends", "no_one"] as const} names={AUDIENCE_LABEL} onChange={(v) => set("privacy", { direct_messages: v })} />
                  <Row label="Allow downloads">
                    <Toggle checked={s.privacy.downloads} onChange={(v) => set("privacy", { downloads: v })} label="Allow downloads" />
                  </Row>
                  <Row label="Show your liked videos">
                    <Toggle checked={s.privacy.liked_videos_public} onChange={(v) => set("privacy", { liked_videos_public: v })} label="Show your liked videos" />
                  </Row>
                  <h2 className="comments-h">Blocked accounts</h2>
                  <BlockedAccounts />
                </>
              ) : null}
              {section === "Notifications" ? (
                <>
                  {(
                    [
                      ["likes", "Likes"],
                      ["comments", "Comments"],
                      ["new_followers", "New followers"],
                      ["mentions", "Mentions"],
                      ["direct_messages", "Direct messages"],
                      ["live", "LIVE from accounts you follow"],
                      ["weekly_summary", "Weekly summary"],
                    ] as const
                  ).map(([k, label]) => (
                    <Row key={k} label={label}>
                      <Toggle checked={s.notifications[k]} onChange={(v) => set("notifications", { [k]: v })} label={label} />
                    </Row>
                  ))}
                  <Choice
                    label="Quiet hours"
                    value={s.notifications.quiet_hours}
                    options={["off", "22-07", "23-08"] as const}
                    names={{ off: "Off", "22-07": "10 PM to 7 AM", "23-08": "11 PM to 8 AM" }}
                    onChange={(v) => set("notifications", { quiet_hours: v })}
                  />
                </>
              ) : null}
              {section === "Content" ? (
                <>
                  <Row label="Restricted mode" sub="Limits videos that may not suit everyone">
                    <Toggle checked={s.content.restricted_mode} onChange={(v) => set("content", { restricted_mode: v })} label="Restricted mode" />
                  </Row>
                  <Row label="Filter keywords" sub="Videos with these words in the caption stay out of your feed">
                    <form
                      className="row"
                      onSubmit={(e) => {
                        e.preventDefault();
                        const k = keyword.trim().toLowerCase();
                        if (k && !s.content.keywords.includes(k)) set("content", { keywords: [...s.content.keywords, k] });
                        setKeyword("");
                      }}
                    >
                      <input type="text" aria-label="Keyword to filter" maxLength={30} value={keyword} onChange={(e) => setKeyword(e.target.value)} />
                      <Button type="submit" disabled={!keyword.trim() || s.content.keywords.length >= 100}>
                        Add
                      </Button>
                    </form>
                  </Row>
                  {s.content.keywords.length ? (
                    <div className="settings-row" style={{ flexWrap: "wrap", justifyContent: "flex-start", gap: 8 }}>
                      {s.content.keywords.map((k) => (
                        <button key={k} type="button" className="sc-pill" aria-label={`Remove ${k}`} onClick={() => set("content", { keywords: s.content.keywords.filter((x) => x !== k) })}>
                          {k} <Icon name="close" size={14} />
                        </button>
                      ))}
                    </div>
                  ) : null}
                  <Row label="Video languages" sub="For You shows videos in these languages first. None chosen: the usual languages where you live.">
                    <div className="row" style={{ flexWrap: "wrap", gap: 8 }} role="group" aria-label="Video languages">
                      {VIDEO_LANGUAGES.map(([code, name]) => {
                        const langs = s.content.languages ?? [];
                        const on = langs.includes(code);
                        return (
                          <button key={code} type="button" className="sc-pill" aria-pressed={on} lang={code}
                            style={on ? { background: "var(--lp-text)", color: "var(--lp-bg)" } : undefined}
                            onClick={() => set("content", { languages: on ? langs.filter((x) => x !== code) : [...langs, code] })}>
                            {name}
                          </button>
                        );
                      })}
                    </div>
                  </Row>
                </>
              ) : null}
              {section === "Screen time" ? (
                <>
                  <Choice
                    label="Daily screen time limit"
                    value={String(s.wellbeing.daily_limit_minutes)}
                    options={LIMITS.map(String)}
                    names={Object.fromEntries(LIMITS.map((l) => [String(l), l === 0 ? "Off" : `${l} minutes`]))}
                    onChange={(v) => set("wellbeing", { daily_limit_minutes: Number(v) as Schemas["WellbeingSettings"]["daily_limit_minutes"] })}
                  />
                  <Row label="Sleep reminder">
                    <Toggle checked={s.wellbeing.sleep_reminder} onChange={(v) => set("wellbeing", { sleep_reminder: v })} label="Sleep reminder" />
                  </Row>
                  <Row label="Break reminder">
                    <Toggle checked={s.wellbeing.break_reminder} onChange={(v) => set("wellbeing", { break_reminder: v })} label="Break reminder" />
                  </Row>
                  <Row label="Daily average this week" sub={usage ? `Last week: ${minutes(usage.last_week_average)} a day` : "Time in the Loop app"}>
                    <strong>{usage ? minutes(usage.this_week_average) : "…"}</strong>
                  </Row>
                  <Row label="Family pairing" sub="Link a teen's account from the Loop app: Settings, Family pairing">
                    <Icon name="family_restroom" />
                  </Row>
                </>
              ) : null}
            </section>
          ) : !error ? (
            <p className="muted">Loading…</p>
          ) : null}
        </div>
      </div>
    </AppShell>
  );
}
