import type { Schemas } from "@loop/api-client";
import { loadDemoMedia } from "./assets";
import { createWorld, ME, newComment, newId, playbackFor, type DemoUser, type DemoWorld } from "./data";

// A pretend core-api for the demo build: answers the app's API calls from
// the in-memory sample world, so the APK works with no server at all. It
// follows the OpenAPI contract's shapes (typed against Schemas) and keeps
// the behaviour simple: things you do (likes, follows, comments, messages,
// posts, gifts, purchases) change the world until the app is closed.

type S = Schemas;

/** The origin the demo build uses; nothing is ever sent there. */
export const DEMO_ORIGIN = "https://demo.loop.invalid";

// The platform fetch, kept before installDemoFetch() replaces the global one.
const realFetch = globalThis.fetch.bind(globalThis);

let world: DemoWorld | null = null;
let worldLoading: Promise<DemoWorld> | null = null;
function getWorld(): Promise<DemoWorld> {
  worldLoading ??= loadDemoMedia().then((m) => (world = createWorld(m)));
  return worldLoading;
}

/** Starts loading the sample media and world early. */
export function warmDemo(): void {
  void getWorld();
}

/** Remembers the phone's own file for a video posted in the demo. */
export function attachDemoUpload(videoId: string, uri: string): void {
  if (world) world.uploads[videoId] = uri;
}

class HttpError extends Error {
  constructor(
    readonly status: number,
    readonly title: string,
  ) {
    super(title);
  }
}
const notFound = () => new HttpError(404, "Not found");

const iso = (t = Date.now()) => new Date(t).toISOString();

interface Req {
  method: string;
  path: string;
  query: URLSearchParams;
  body: any; // eslint-disable-line @typescript-eslint/no-explicit-any
  params: Record<"id" | "vid" | "type" | "day", string>;
  w: DemoWorld;
}
type Handler = (r: Req) => unknown;
const routes: { method: string; re: RegExp; keys: string[]; fn: Handler }[] = [];
function route(method: string, pattern: string, fn: Handler) {
  const keys: string[] = [];
  const re = new RegExp("^" + pattern.replace(/\{(\w+)\}/g, (_, k: string) => (keys.push(k), "([^/]+)")) + "$");
  routes.push({ method, re, keys, fn });
}

/** One page of a list, with an offset cursor. */
function page<T>(items: T[], q: URLSearchParams, def = 20): { items: T[]; next_cursor: string | null } {
  const from = Number(q.get("cursor") ?? 0) || 0;
  const limit = Math.min(Number(q.get("limit") ?? def) || def, 100);
  const slice = items.slice(from, from + limit);
  return { items: slice, next_cursor: from + limit < items.length ? String(from + limit) : null };
}

// ---- helpers over the world ----
function user(w: DemoWorld, idOrHandle: string): DemoUser {
  const u = w.users.find((x) => x.id === idOrHandle || x.handle === idOrHandle.replace(/^@/, ""));
  if (!u) throw notFound();
  return u;
}
const publicUser = ({ id, handle, display_name, created_at, bio, link, photo_url }: DemoUser): S["User"] => ({ id, handle, display_name, created_at, bio, link, ...(photo_url ? { photo_url } : {}) });
/** The demo user as they see themselves: also whether they closed the account. */
const self = (w: DemoWorld): S["User"] => {
  const u = user(w, ME);
  return { ...publicUser(u), ...(u.closure ? { closure: u.closure } : {}) };
};
const follows = (w: DemoWorld, a: string, b: string) => w.follows.has(`${a}>${b}`);
function profile(w: DemoWorld, u: DemoUser): S["UserProfile"] {
  const followers = u.followers + (follows(w, ME, u.id) ? 1 : 0);
  const following = u.id === ME ? [...w.follows].filter((p) => p.startsWith(`${ME}>`)).length : u.following;
  return {
    ...publicUser(u),
    followers_count: followers,
    following_count: following,
    likes_count: u.likes,
    viewer_follows: follows(w, ME, u.id),
    viewer_notified: w.notified.has(u.id),
    viewer_blocks: w.blocked.has(u.id),
    private_account: u.id === ME ? w.settings.privacy.private_account : false,
  };
}
/** Videos as stored, with scheduled and processing ones moved on by the clock. */
function tick(w: DemoWorld) {
  const now = Date.now();
  for (const v of w.videos) {
    if ((v.state === "processing" || v.state === "uploaded") && now - Date.parse(v.created_at) > 4000) {
      v.state = v.publish_at && Date.parse(v.publish_at) > now ? "scheduled" : "published";
      if (v.state === "published") v.published_at = iso();
      v.playback = playbackFor(w.media, w.videos.length, w.uploads[v.id]);
    }
    if (v.state === "scheduled" && v.publish_at && Date.parse(v.publish_at) <= now) {
      v.state = "published";
      v.published_at = v.publish_at;
    }
  }
  for (const s of w.streams) {
    if (s.status === "created" && now - Date.parse(s.created_at) > 2500) {
      s.status = "live";
      s.started_at = iso();
    }
    if (s.status === "live") {
      const since = now - Date.parse(s.started_at ?? s.created_at);
      s.viewers = s.creator_id === ME ? Math.min(60, Math.floor(since / 2500)) : Math.max(20, s.peak_viewers - 30 + Math.round(Math.sin(now / 9000 + s.title.length) * 12));
      s.peak_viewers = Math.max(s.peak_viewers, s.viewers);
    }
  }
  for (const b of w.battles) {
    if (b.status === "active") {
      const t = Math.floor((now - Date.parse(b.started_at!)) / 1000);
      b.invitee.score = Math.floor(t * 7.3);
      if (b.ends_at && Date.parse(b.ends_at) <= now) {
        b.status = "ended";
        b.ended_at = b.ends_at;
        b.winner = b.inviter.score > b.invitee.score ? "inviter" : b.inviter.score < b.invitee.score ? "invitee" : "draw";
      }
    }
  }
}
const visible = (w: DemoWorld, v: S["Video"]) => v.state === "published" && !w.blocked.has(v.creator_id);
const newest = (a: S["Video"], b: S["Video"]) => Date.parse(b.published_at ?? b.created_at) - Date.parse(a.published_at ?? a.created_at);
function stats(w: DemoWorld, id: string): S["VideoStats"] {
  const b = w.base[id] ?? { likes: 0, saves: 0 };
  return {
    likes_count: b.likes + (w.liked.has(id) ? 1 : 0),
    comments_count: w.comments.filter((c) => c.video_id === id).length,
    saves_count: b.saves + (w.saved.has(id) ? 1 : 0),
    liked: w.liked.has(id),
    saved: w.saved.has(id),
    reposts_count: w.reposts.filter((r) => r.video === id).length,
    reposted: w.reposts.some((r) => r.video === id && r.user === ME),
  };
}
/** The videos with these ids that can be watched, in the same order. */
const byIds = (w: DemoWorld, ids: string[]) => ids.flatMap((id) => w.videos.find((v) => v.id === id && visible(w, v)) ?? []);
const people = (w: DemoWorld, ids: string[]) => ids.flatMap((id) => w.users.find((u) => u.id === id) ?? []).map(publicUser);
function comment(w: DemoWorld, id: string) {
  const c = w.comments.find((x) => x.id === id);
  if (!c) throw notFound();
  return c;
}
const shown = (w: DemoWorld, c: S["Comment"]) => !w.blocked.has(c.author_id);
const commentOut = (w: DemoWorld, c: S["Comment"]): S["Comment"] => ({ ...c, replies_count: w.comments.filter((r) => r.parent_id === c.id && shown(w, r)).length });
const byTime = (a: { created_at: string }, b: { created_at: string }) => Date.parse(a.created_at) - Date.parse(b.created_at);
/** Lets someone follow the demo user. */
function letIn(w: DemoWorld, id: string) {
  if (!w.requests.delete(id)) return;
  w.follows.add(`${id}>${ME}`);
  user(w, ME).followers += 1;
}
function unfollow(w: DemoWorld, id: string) {
  w.follows.delete(`${ME}>${id}`);
  w.notified.delete(id); // the bell goes with the follow
}
function video(w: DemoWorld, id: string) {
  const v = w.videos.find((x) => x.id === id);
  if (!v) throw notFound();
  return v;
}
function search<T>(items: T[], q: string | null, text: (t: T) => string): T[] {
  const needle = (q ?? "").trim().toLowerCase().replace(/^[#@]/, "");
  return needle ? items.filter((t) => text(t).toLowerCase().includes(needle)) : items;
}
function bump(w: DemoWorld, convId: string) {
  const c = w.conversations.find((x) => x.id === convId);
  const last = w.messages.filter((m) => m.conversation_id === convId).at(-1);
  if (c && last) {
    c.last_message = last;
    c.updated_at = last.created_at;
  }
}
const replies = ["Haha yes 😄", "Sounds good!", "Totally agree", "ok see you then", "እሺ 👍", "Send me the link?"];
const chatLines = ["🔥🔥", "hi from Adama 👋", "this is so relaxing", "ሰላም!", "how long have you been doing this?", "❤️❤️❤️", "first time here", "Akkam jirtu!"];

// ---- profile and people ----
route("GET", "/users/me", ({ w }) => self(w));
route("PATCH", "/users/me", ({ w, body }) => {
  const u = user(w, ME);
  if (typeof body.handle === "string") {
    const handle = body.handle.toLowerCase();
    if (w.users.some((x) => x.id !== ME && x.handle === handle)) throw new HttpError(409, "That username is taken");
    u.handle = handle;
  }
  if (typeof body.display_name === "string") u.display_name = body.display_name;
  if (typeof body.bio === "string") u.bio = body.bio;
  if (typeof body.link === "string") u.link = body.link || null;
  return self(w);
});
route("PUT", "/users/me/photo", ({ w, body }) => {
  if (typeof body !== "string") throw new HttpError(422, "That is not a picture");
  user(w, ME).photo_url = body;
  return self(w);
});
route("DELETE", "/users/me/photo", ({ w }) => void delete user(w, ME).photo_url);
route("PUT", "/users/me/closure", ({ w, body }) => {
  const kind: S["ClosureKind"] = body.kind === "deletion" ? "deletion" : "deactivated";
  return (user(w, ME).closure = { kind, requested_at: iso(), ...(kind === "deletion" ? { erase_at: iso(Date.now() + 30 * 86_400_000) } : {}) });
});
route("DELETE", "/users/me/closure", ({ w }) => void delete user(w, ME).closure);
route("GET", "/users/me/export", ({ w }) => ({
  account: self(w),
  videos: w.videos.filter((v) => v.creator_id === ME),
  comments: w.comments.filter((c) => c.author_id === ME),
  likes: [...w.liked],
  saves: [...w.saved],
  messages: w.messages.filter((m) => m.sender_id === ME),
  coins: { balance: w.coins, transactions: w.transactions },
  orders: w.orders,
  settings: w.settings,
}));
route("GET", "/users/me/saves", ({ w, query }) => page(byIds(w, [...w.saved].reverse()), query));
route("GET", "/users/me/blocks", ({ w, query }) => page(people(w, [...w.blocked].reverse()), query));
route("GET", "/users/me/follow-requests", ({ w, query }) => page(people(w, [...w.requests]), query));
route("PUT", "/users/me/follow-requests/{id}", ({ w, params }) => letIn(w, params.id));
route("DELETE", "/users/me/follow-requests/{id}", ({ w, params }) => void w.requests.delete(params.id));
route("DELETE", "/users/me/followers/{id}", ({ w, params }) => {
  if (w.follows.delete(`${params.id}>${ME}`)) user(w, ME).followers -= 1;
});
route("GET", "/users/{id}", ({ w, params }) => profile(w, user(w, params.id)));
route("GET", "/users/{id}/videos", ({ w, params, query }) => {
  const u = user(w, params.id);
  const mine = u.id === ME;
  return page(w.videos.filter((v) => v.creator_id === u.id && (mine ? v.state !== "removed" : v.state === "published")).sort(newest), query);
});
route("PUT", "/users/{id}/follow", ({ w, params }) => void w.follows.add(`${ME}>${user(w, params.id).id}`));
route("DELETE", "/users/{id}/follow", ({ w, params }) => unfollow(w, user(w, params.id).id));
route("PUT", "/users/{id}/post-notifications", ({ w, params }) => {
  const u = user(w, params.id);
  if (!follows(w, ME, u.id)) throw new HttpError(422, "Follow them first");
  w.notified.add(u.id);
});
route("DELETE", "/users/{id}/post-notifications", ({ w, params }) => void w.notified.delete(params.id));
// The lists hold the sample people only, so they are shorter than the counts.
route("GET", "/users/{id}/followers", ({ w, params, query }) => {
  const { id } = user(w, params.id);
  return page(w.users.filter((u) => follows(w, u.id, id) && !w.blocked.has(u.id)).map(publicUser), query);
});
route("GET", "/users/{id}/following", ({ w, params, query }) => {
  const { id } = user(w, params.id);
  return page(w.users.filter((u) => follows(w, id, u.id) && !w.blocked.has(u.id)).map(publicUser), query);
});
route("GET", "/users/{id}/suggestions", ({ w, params }) => {
  const { id } = user(w, params.id);
  return { items: w.users.filter((u) => u.id !== ME && u.id !== id && !follows(w, ME, u.id) && !w.blocked.has(u.id)).map(publicUser) } satisfies S["UserList"];
});
route("GET", "/users/{id}/likes", ({ w, params, query }) => page(params.id === ME ? byIds(w, [...w.liked].reverse()) : [], query));
route("GET", "/users/{id}/reposts", ({ w, params, query }) => page(byIds(w, w.reposts.filter((r) => r.user === params.id).map((r) => r.video)), query));
route("PUT", "/users/{id}/block", ({ w, params }) => {
  const u = user(w, params.id);
  w.blocked.add(u.id);
  unfollow(w, u.id);
  w.requests.delete(u.id);
  if (w.follows.delete(`${u.id}>${ME}`)) user(w, ME).followers -= 1;
});
route("DELETE", "/users/{id}/block", ({ w, params }) => void w.blocked.delete(user(w, params.id).id));
route("POST", "/users/{id}/profile-views", () => undefined);
route("GET", "/search/users", ({ w, query }) => page(search(w.users.filter((u) => u.id !== ME && !w.blocked.has(u.id)), query.get("q"), (u) => `${u.handle} ${u.display_name}`).map(publicUser), query));

// ---- videos, feed, comments ----
route("GET", "/feed", ({ w, query }) => {
  const now = Date.now();
  const all = w.videos.filter((v) => visible(w, v));
  const own = all.filter((v) => v.creator_id === ME && now - Date.parse(v.published_at ?? v.created_at) < 10 * 60_000).sort(newest);
  const rest = all.filter((v) => !own.includes(v)).sort(newest);
  return page([...own, ...rest], query, 10);
});
route("GET", "/feed/following", ({ w, query }) => page(w.videos.filter((v) => visible(w, v) && follows(w, ME, v.creator_id)).sort(newest), query, 10));
route("GET", "/videos/{id}", ({ w, params }) => video(w, params.id));
route("DELETE", "/videos/{id}", ({ w, params }) => {
  const { id, creator_id } = video(w, params.id);
  if (creator_id !== ME) throw new HttpError(403, "Not your video");
  w.videos = w.videos.filter((v) => v.id !== id);
  w.comments = w.comments.filter((c) => c.video_id !== id);
  w.reposts = w.reposts.filter((r) => r.video !== id);
  w.pins = w.pins.filter((p) => p.target_id !== id);
  for (const p of w.playlists) p.videos = p.videos.filter((v) => v !== id);
});
route("PUT", "/videos/{id}/repost", ({ w, params }) => {
  const v = video(w, params.id);
  if (v.creator_id === ME || v.audience !== "everyone") throw new HttpError(422, "This video can't be reposted");
  if (!w.reposts.some((r) => r.video === v.id && r.user === ME)) w.reposts.unshift({ user: ME, video: v.id });
});
route("DELETE", "/videos/{id}/repost", ({ w, params }) => void (w.reposts = w.reposts.filter((r) => !(r.video === params.id && r.user === ME))));
route("PATCH", "/videos/{id}", ({ w, params, body }) => Object.assign(video(w, params.id), body));
route("GET", "/videos/{id}/stats", ({ w, params }) => stats(w, video(w, params.id).id));
route("PUT", "/videos/{id}/like", ({ w, params }) => void w.liked.add(params.id));
route("DELETE", "/videos/{id}/like", ({ w, params }) => void w.liked.delete(params.id));
route("PUT", "/videos/{id}/save", ({ w, params }) => void w.saved.add(params.id));
route("DELETE", "/videos/{id}/save", ({ w, params }) => void w.saved.delete(params.id));
route("POST", "/videos/{id}/views", () => undefined);
route("GET", "/videos/{id}/comments", ({ w, params, query }) => {
  const top = (a: S["Comment"], b: S["Comment"]) => Number(b.pinned) - Number(a.pinned) || b.likes_count - a.likes_count || byTime(b, a);
  const list = w.comments.filter((c) => c.video_id === params.id && !c.parent_id && shown(w, c));
  return page(list.sort(query.get("sort") === "top" ? top : byTime).map((c) => commentOut(w, c)), query);
});
route("POST", "/videos/{id}/comments", ({ w, params, body }) => {
  video(w, params.id);
  // Replies are one level deep: a reply to a reply joins the same thread.
  const to = body.parent_id ? comment(w, String(body.parent_id)) : null;
  const c = newComment({ id: newId(), video_id: params.id, author_id: ME, parent_id: to ? (to.parent_id ?? to.id) : null, body: String(body.body ?? ""), created_at: iso() });
  w.comments.push(c);
  return [201, c];
});
route("GET", "/comments/{id}", ({ w, params }) => commentOut(w, comment(w, params.id)));
route("PATCH", "/comments/{id}", ({ w, params, body }) => {
  const c = comment(w, params.id);
  if (c.author_id !== ME) throw new HttpError(403, "Not your comment");
  c.body = String(body.body ?? c.body);
  c.edited_at = iso();
  return commentOut(w, c);
});
route("DELETE", "/comments/{id}", ({ w, params }) => {
  const c = comment(w, params.id);
  if (c.author_id !== ME && video(w, c.video_id).creator_id !== ME) throw new HttpError(403, "Not your comment");
  w.comments = w.comments.filter((x) => x.id !== c.id && x.parent_id !== c.id);
});
route("GET", "/comments/{id}/replies", ({ w, params, query }) => page(w.comments.filter((c) => c.parent_id === params.id && shown(w, c)).sort(byTime), query));
function likeComment(w: DemoWorld, id: string, on: boolean) {
  const c = comment(w, id);
  if (c.liked !== on) c.likes_count += on ? 1 : -1;
  c.liked = on;
}
route("PUT", "/comments/{id}/like", ({ w, params }) => likeComment(w, params.id, true));
route("DELETE", "/comments/{id}/like", ({ w, params }) => likeComment(w, params.id, false));
function pinComment(w: DemoWorld, id: string, on: boolean) {
  const c = comment(w, id);
  if (video(w, c.video_id).creator_id !== ME) throw new HttpError(403, "Not your video");
  if (c.parent_id) throw new HttpError(422, "Replies can't be pinned");
  if (on) for (const x of w.comments) if (x.video_id === c.video_id) x.pinned = false;
  c.pinned = on;
}
route("PUT", "/comments/{id}/pin", ({ w, params }) => pinComment(w, params.id, true));
route("DELETE", "/comments/{id}/pin", ({ w, params }) => pinComment(w, params.id, false));
route("POST", "/comments/{id}/gifts", ({ w, params, body }) => {
  const c = comment(w, params.id);
  if (video(w, c.video_id).creator_id !== ME) throw new HttpError(403, "Not your video");
  if (c.author_id === ME) throw new HttpError(422, "You can't send yourself a gift");
  const g = gifts.find((x) => x.id === body.gift_id);
  if (!g) throw notFound();
  const count = Number(body.count ?? 1);
  const coins = g.coins * count;
  if (coins > w.coins) throw new HttpError(422, "Not enough coins");
  w.coins -= coins;
  const id = newId();
  w.transactions.unshift({ id: newId(), kind: "gift_sent", coins: -coins, reference: id, created_at: iso() });
  // The badge names the most valuable gift so far.
  const best = c.gifts && (gifts.find((x) => x.name === c.gifts!.name)?.coins ?? 0) > g.coins ? c.gifts : g;
  c.gifts = { count: (c.gifts?.count ?? 0) + count, coins: (c.gifts?.coins ?? 0) + coins, name: best.name, icon: best.icon };
  return [201, { id, comment_id: c.id, gift_id: g.id, count, coins, balance: w.coins, created_at: iso() } satisfies S["CommentGiftSent"]];
});
route("POST", "/videos/uploads", ({ w, body }) => {
  const id = newId();
  w.videos.push({
    id,
    creator_id: ME,
    state: "awaiting_upload",
    caption: String(body.caption ?? ""),
    created_at: iso(),
    audience: body.audience ?? "everyone",
    allow_comments: body.allow_comments ?? true,
    allow_duet: body.allow_duet ?? true,
    ...(body.location ? { location: body.location } : {}),
    ...(body.publish_at ? { publish_at: body.publish_at } : {}),
    ...(body.sound_id ? { sound_id: body.sound_id } : {}),
    ...(body.remix ? { remix: { video_id: body.remix.video_id, kind: body.remix.kind } } : {}),
  });
  w.base[id] = { likes: 0, saves: 0 };
  const ticket: S["UploadTicket"] = { video_id: id, upload_url: `${DEMO_ORIGIN}/upload/${id}`, upload_method: "PUT", required_headers: {}, expires_at: iso(Date.now() + 3_600_000) };
  return [201, ticket];
});
route("POST", "/videos/{id}/complete", ({ w, params }) => {
  const v = video(w, params.id);
  v.state = "processing";
  v.created_at = iso();
  return [202, v];
});

// ---- sounds, discover, search ----
route("GET", "/search/videos", ({ w, query }) => page(search(w.videos.filter((v) => visible(w, v)), query.get("q"), (v) => v.caption).sort(newest), query));
route("GET", "/search/sounds", ({ w, query }) => page(search(w.sounds, query.get("q"), (s) => s.title), query));
route("GET", "/search/live", ({ w, query }) => page(search(w.streams.filter((s) => s.status === "live" && s.creator_id !== ME), query.get("q"), (s) => `${s.title} ${s.topic}`), query));
route("GET", "/discover/trends", ({ w }) => {
  const counts = new Map<string, number>();
  for (const v of w.videos) for (const m of v.caption.matchAll(/#([\p{L}\p{N}_]+)/gu)) counts.set(m[1]!, (counts.get(m[1]!) ?? 0) + 1);
  const hashtags = [...counts].sort((a, b) => b[1] - a[1]).slice(0, 8).map(([tag, n]) => ({ tag, video_count: n * 1830 + tag.length * 211 }));
  return { hashtags, sounds: w.sounds.slice(0, 4) } satisfies S["Trends"];
});
route("GET", "/sounds/{id}", ({ w, params }) => w.sounds.find((s) => s.id === params.id) ?? (() => { throw notFound(); })());
route("GET", "/sounds/{id}/videos", ({ w, params, query }) => page(w.videos.filter((v) => v.sound_id === params.id && visible(w, v)).sort(newest), query));

// ---- playlists ----
const pl = (w: DemoWorld, id: string) => w.playlists.find((p) => p.id === id) ?? (() => { throw notFound(); })();
const plOut = ({ videos, ...p }: DemoWorld["playlists"][number]): S["Playlist"] => ({ ...p, video_count: videos.length });
route("GET", "/users/{id}/playlists", ({ w, params, query }) => page(w.playlists.filter((p) => p.owner_id === user(w, params.id).id).map(plOut), query));
route("POST", "/playlists", ({ w, body }) => {
  const p = { id: newId(), owner_id: ME, name: String(body.name ?? "Playlist"), video_count: 0, created_at: iso(), videos: [] as string[] };
  w.playlists.push(p);
  return [201, plOut(p)];
});
route("GET", "/playlists/{id}", ({ w, params }) => plOut(pl(w, params.id)));
route("PATCH", "/playlists/{id}", ({ w, params, body }) => {
  const p = pl(w, params.id);
  p.name = String(body.name ?? p.name);
  return plOut(p);
});
route("DELETE", "/playlists/{id}", ({ w, params }) => void (w.playlists = w.playlists.filter((p) => p.id !== params.id)));
route("GET", "/playlists/{id}/videos", ({ w, params, query }) => page(pl(w, params.id).videos.map((v) => video(w, v)), query));
route("PUT", "/playlists/{id}/videos/{vid}", ({ w, params }) => {
  const p = pl(w, params.id);
  if (!p.videos.includes(params.vid)) p.videos.push(params.vid);
  return plOut(p);
});
route("DELETE", "/playlists/{id}/videos/{vid}", ({ w, params }) => {
  const p = pl(w, params.id);
  p.videos = p.videos.filter((v) => v !== params.vid);
  return plOut(p);
});

// ---- notifications ----
route("GET", "/notifications", ({ w, query }) => page([...w.notifications].sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at)), query));
route("GET", "/notifications/unread", ({ w }) => ({ count: w.notifications.filter((n) => !n.read).length }));
route("POST", "/notifications/read", ({ w }) => void w.notifications.forEach((n) => (n.read = true)));

// ---- messages ----
route("GET", "/conversations", ({ w, query }) => {
  const requests = query.get("requests") === "true";
  return page(
    w.conversations.filter((c) => c.request === requests && !w.blocked.has(c.other_user_id)).sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at)),
    query,
  );
});
route("POST", "/conversations", ({ w, body }) => {
  const other = user(w, String(body.user_id)).id;
  let c = w.conversations.find((x) => x.other_user_id === other);
  if (!c) {
    c = { id: newId(), other_user_id: other, request: false, unread: false, updated_at: iso() };
    w.conversations.push(c);
  }
  return c;
});
const conv = (w: DemoWorld, id: string) => w.conversations.find((c) => c.id === id) ?? (() => { throw notFound(); })();
route("GET", "/conversations/{id}/messages", ({ w, params, query }) => {
  conv(w, params.id);
  return page(w.messages.filter((m) => m.conversation_id === params.id).sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at)), query, 50);
});
route("POST", "/conversations/{id}/messages", ({ w, params, body }) => {
  const c = conv(w, params.id);
  c.request = false;
  const m: S["Message"] = { id: newId(), conversation_id: c.id, sender_id: ME, body: String(body.body ?? ""), created_at: iso(), ...(body.video_id ? { video_id: String(body.video_id) } : {}) };
  w.messages.push(m);
  bump(w, c.id);
  // The other person answers a moment later.
  setTimeout(() => {
    w.messages.push({ id: newId(), conversation_id: c.id, sender_id: c.other_user_id, body: replies[w.messages.length % replies.length]!, created_at: iso() });
    c.unread = true;
    bump(w, c.id);
  }, 2500);
  return [201, m];
});
route("PUT", "/conversations/{id}/acceptance", ({ w, params }) => void (conv(w, params.id).request = false));
route("POST", "/conversations/{id}/read", ({ w, params }) => void (conv(w, params.id).unread = false));

// ---- safety: reports, account status, appeals ----
route("POST", "/reports", ({ w, body }) => {
  const r: S["Report"] = { id: newId(), target_type: body.target_type, target_id: body.target_id, reason: body.reason, sub_reason: body.sub_reason ?? "", details: body.details ?? "", at_ms: body.at_ms ?? null, status: "open", decision_note: "", created_at: iso(), decided_at: null };
  w.reports.unshift(r);
  if (body.block && body.target_type === "user") w.blocked.add(body.target_id);
  return [201, r];
});
route("GET", "/reports/mine", ({ w, query }) => page(w.reports, query));
route("GET", "/account/status", ({ w }) => ({ strikes: 0, removed_videos: [], appeals: w.appeals }) satisfies S["AccountStatus"]);
route("POST", "/appeals", ({ w, body }) => {
  const a: S["Appeal"] = { id: newId(), appellant_id: ME, target_type: body.target_type, target_id: body.video_id ?? ME, original_action: body.target_type === "video" ? "removed" : "restricted", original_reason: "", statement: String(body.statement ?? ""), status: "pending", decision_note: "", created_at: iso(), decided_at: null };
  w.appeals.unshift(a);
  return [201, a];
});

// ---- support ----
const ticket = (w: DemoWorld, id: string) => w.tickets.find((t) => t.id === id) ?? (() => { throw notFound(); })();
route("GET", "/support/tickets", ({ w, query }) => page(w.tickets.map(({ messages: _m, ...t }) => t), query));
route("POST", "/support/tickets", ({ w, body }) => {
  const t: S["SupportTicketDetail"] = {
    id: newId(),
    number: 1043 + w.tickets.length,
    subject: String(body.subject ?? ""),
    category: body.category ?? "other",
    channel: "app",
    status: "new",
    created_at: iso(),
    updated_at: iso(),
    messages: [{ id: newId(), from_agent: false, body: String(body.body ?? ""), created_at: iso() }],
  };
  w.tickets.unshift(t);
  setTimeout(() => {
    t.messages.push({ id: newId(), from_agent: true, body: "Thanks for reaching out! This is the demo build, so a sample agent answers. In the real app the support team replies here.", created_at: iso() });
    t.status = "pending";
    t.updated_at = iso();
  }, 4000);
  return [201, t];
});
route("GET", "/support/tickets/{id}", ({ w, params }) => ticket(w, params.id));
route("POST", "/support/tickets/{id}/messages", ({ w, params, body }) => {
  const t = ticket(w, params.id);
  t.messages.push({ id: newId(), from_agent: false, body: String(body.body ?? ""), created_at: iso() });
  t.status = "open";
  t.updated_at = iso();
  return t;
});

// ---- LIVE ----
const stream = (w: DemoWorld, id: string) => w.streams.find((s) => s.id === id) ?? (() => { throw notFound(); })();
route("GET", "/live/eligibility", () => ({ eligible: true, reasons: [] }) satisfies S["LiveEligibility"]);
route("GET", "/live/streams", ({ w, query }) => page(w.streams.filter((s) => s.status === "live" && s.creator_id !== ME && !w.blocked.has(s.creator_id)), query));
route("GET", "/live/streams/mine", ({ w, query }) => page(w.streams.filter((s) => s.creator_id === ME).reverse(), query));
route("POST", "/live/streams", ({ w, body }) => {
  const s: S["LiveStream"] = { id: newId(), creator_id: ME, title: String(body.title ?? ""), topic: String(body.topic ?? ""), status: "created", created_at: iso(), started_at: null, ended_at: null, stop_reason: "", viewers: 0, peak_viewers: 0, followers_only: !!body.followers_only, playback: { hls_url: w.media.clips[0]! } };
  w.streams.push(s);
  return [201, { stream: s, ingest_url: "rtmp://demo.loop.invalid/live", stream_key: "demo-stream-key" } satisfies S["LiveStreamSetup"]];
});
route("GET", "/live/streams/{id}", ({ w, params }) => stream(w, params.id));
route("POST", "/live/streams/{id}/end", ({ w, params }) => {
  const s = stream(w, params.id);
  s.status = "ended";
  s.ended_at = iso();
  return s;
});
route("POST", "/live/streams/{id}/watch", ({ w, params }) => stream(w, params.id));
route("GET", "/live/streams/{id}/chat", ({ w, params, query }) => {
  const s = stream(w, params.id);
  // Viewers keep chatting while you watch.
  const mine = w.chat.filter((c) => c.stream_id === s.id);
  const last = mine.at(-1);
  if (s.status === "live" && (!last || Date.now() - Date.parse(last.created_at) > 3500)) {
    const n = w.chat.length;
    w.chat.push({ id: newId(), stream_id: s.id, author_id: w.users[1 + (n % 7)]!.id, body: chatLines[n % chatLines.length]!, created_at: iso() });
  }
  return page(w.chat.filter((c) => c.stream_id === s.id).sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at)), query, 50);
});
route("POST", "/live/streams/{id}/chat", ({ w, params, body }) => {
  const m: S["LiveChatMessage"] = { id: newId(), stream_id: stream(w, params.id).id, author_id: ME, body: String(body.body ?? ""), created_at: iso() };
  w.chat.push(m);
  return [201, m];
});
route("POST", "/live/streams/{id}/gifts", ({ w, params, body }) => {
  const s = stream(w, params.id);
  const g = gifts.find((x) => x.id === body.gift_id);
  if (!g) throw notFound();
  const count = Math.max(1, Number(body.count ?? 1));
  const coins = g.coins * count;
  if (coins > w.coins) throw new HttpError(402, "Not enough coins");
  w.coins -= coins;
  const id = newId();
  w.transactions.unshift({ id: newId(), kind: "gift_sent", coins: -coins, reference: id, created_at: iso() });
  w.chat.push({ id: newId(), stream_id: s.id, author_id: ME, body: "", created_at: iso(), gift: { id: g.id, name: g.name, icon: g.icon, coins: g.coins, count } });
  for (const b of w.battles) if (b.status === "active" && b.inviter.stream_id === s.id) b.inviter.score += coins;
  return [201, { id, stream_id: s.id, gift_id: g.id, count, coins, balance: w.coins, created_at: iso() } satisfies S["GiftSent"]];
});
route("GET", "/live/streams/{id}/battle", ({ w, params }) => {
  const b = [...w.battles].reverse().find((x) => (x.inviter.stream_id === params.id || x.invitee.stream_id === params.id) && (x.status === "active" || x.status === "invited" || Date.now() - Date.parse(x.ended_at ?? iso()) < 15_000));
  if (!b) throw notFound();
  return b;
});
route("POST", "/live/streams/{id}/battles", ({ w, params, body }) => {
  const mine = stream(w, params.id);
  const them = stream(w, String(body.opponent_stream_id));
  const d = Number(body.duration_s ?? 60);
  const now = Date.now();
  const b: S["LiveBattle"] = {
    id: newId(),
    status: "active",
    duration_s: d,
    inviter: { stream_id: mine.id, host_id: mine.creator_id, score: 0, hls_url: mine.playback?.hls_url },
    invitee: { stream_id: them.id, host_id: them.creator_id, score: 0, hls_url: them.playback?.hls_url },
    created_at: iso(now),
    started_at: iso(now),
    ends_at: iso(now + d * 1000),
  };
  w.battles.push(b);
  return [201, b];
});
route("POST", "/live/battles/{id}/answer", ({ w, params, body }) => {
  const b = w.battles.find((x) => x.id === params.id);
  if (!b) throw notFound();
  if (body.answer !== "accept") {
    b.status = body.answer === "decline" ? "declined" : "cancelled";
    b.ended_at = iso();
  }
  return b;
});

// ---- analytics ----
route("GET", "/analytics/overview", ({ w, query }) => {
  const days = Number(query.get("days") ?? 7) || 7;
  const now = Date.now();
  const daily = [...Array(days)].map((_, i) => {
    const d = new Date(now - (days - 1 - i) * 86_400_000);
    const k = (i * 37 + 11) % 23;
    return { date: d.toISOString().slice(0, 10), views: 300 + k * 41, likes: 30 + k * 4, comments: 4 + (k % 7), follows: 1 + (k % 5) };
  });
  const sum = (f: (x: (typeof daily)[number]) => number) => daily.reduce((a, x) => a + f(x), 0);
  const m = (v: number): S["AnalyticsMetric"] => ({ value: v, previous: Math.round(v * 0.82) });
  return {
    days,
    from: iso(now - days * 86_400_000),
    to: iso(now),
    video_views: m(sum((x) => x.views)),
    profile_views: m(Math.round(sum((x) => x.views) * 0.12)),
    likes: m(sum((x) => x.likes)),
    comments: m(sum((x) => x.comments)),
    new_followers: m(sum((x) => x.follows)),
    avg_watch_ms: 4200,
    daily,
    sources: [
      { source: "feed", views: Math.round(sum((x) => x.views) * 0.71) },
      { source: "profile", views: Math.round(sum((x) => x.views) * 0.14) },
      { source: "search", views: Math.round(sum((x) => x.views) * 0.09) },
      { source: "link", views: Math.round(sum((x) => x.views) * 0.06) },
    ],
    top_videos: w.videos.filter((v) => v.creator_id === ME && v.state === "published").map((v, i) => ({ video_id: v.id, views: Math.round(sum((x) => x.views) * 0.6) - i * 40, avg_watch_ms: 4200 - i * 300 })),
  } satisfies S["CreatorAnalytics"];
});

// ---- coins and gifts ----
const gifts: S["Gift"][] = [
  ["7c0a0003-0000-4000-8000-000000000001", "Rose", "local_florist", 1],
  ["7c0a0003-0000-4000-8000-000000000005", "Coffee", "coffee", 5],
  ["7c0a0003-0000-4000-8000-000000000020", "Star", "star", 20],
  ["7c0a0003-0000-4000-8000-000000000099", "Rocket", "rocket_launch", 99],
  ["7c0a0003-0000-4000-8000-000000000299", "Crown", "workspace_premium", 299],
  ["7c0a0003-0000-4000-8000-000000000999", "Galaxy", "auto_awesome", 999],
].map(([id, name, icon, coins]) => ({ id: id as string, name: name as string, icon: icon as string, coins: coins as number }));
const packPrices: Record<string, number[]> = { USD: [99, 499, 999, 1999, 4999, 6499], ETB: [15900, 79900, 159900, 319900, 799900, 1039900] };
const packCoins = [70, 350, 700, 1400, 3500, 5000];
function packs(currency: string): S["CoinPack"][] {
  const cur = packPrices[currency] ? currency : "USD";
  return packCoins.map((coins, i) => ({ id: `7c0a000${cur === "USD" ? 1 : 2}-0000-4000-8000-${String(coins).padStart(12, "0")}`, coins, price: { currency: cur, minor_units: packPrices[cur]![i]! }, active: true, created_at: "2026-12-11T00:00:00Z" }));
}
route("GET", "/coins/packs", ({ query }) => ({ items: packs(query.get("currency") ?? "USD") }));
route("GET", "/coins/wallet", ({ w }) => ({ coins: w.coins }));
route("GET", "/coins/wallet/transactions", ({ w, query }) => page(w.transactions, query));
route("POST", "/coins/purchases", ({ w, body }) => {
  const pack = [...packs("USD"), ...packs("ETB")].find((p) => p.id === body.pack_id);
  if (!pack) throw notFound();
  const p: S["CoinPurchase"] = { id: newId(), pack_id: pack.id, coins: pack.coins, price: pack.price, provider: "demo", status: "completed", checkout_url: null, failure_reason: null, created_at: iso(), completed_at: iso() };
  w.purchases.push(p);
  w.coins += pack.coins;
  w.transactions.unshift({ id: newId(), kind: "purchase", coins: pack.coins, reference: p.id, created_at: iso() });
  return [201, p];
});
route("GET", "/coins/purchases/{id}", ({ w, params }) => w.purchases.find((p) => p.id === params.id) ?? (() => { throw notFound(); })());
route("POST", "/coins/play-purchases", () => {
  throw new HttpError(409, "Google Play is not used in the demo");
});
route("GET", "/coins/gifts", () => ({ items: gifts }));
route("GET", "/coins/earnings", () => ({ currency: "ETB", gifts: 37, diamonds: 1840, on_hold: 420, released: 1420, available: 1420 }) satisfies S["GiftEarnings"]);

// ---- shop ----
const product = (w: DemoWorld, id: string) => w.products.find((p) => p.id === id) ?? (() => { throw notFound(); })();
const cartOut = (w: DemoWorld): S["Cart"] => ({ items: w.cart.map((l) => ({ product: product(w, l.product), quantity: l.quantity })) });
const order = (w: DemoWorld, id: string) => w.orders.find((o) => o.id === id) ?? (() => { throw notFound(); })();
route("GET", "/shop/products", ({ w, query }) => {
  const cat = query.get("category");
  const seller = query.get("seller_id");
  return page(search(w.products.filter((p) => p.status === "live" && (!cat || p.category === cat) && (!seller || p.seller_id === seller)), query.get("q"), (p) => `${p.title} ${p.description}`), query);
});
route("GET", "/shop/products/{id}", ({ w, params }) => product(w, params.id));
route("GET", "/shop/seller/products", ({ w, query }) => page(w.products.filter((p) => p.seller_id === ME && (!query.get("status") || p.status === query.get("status"))), query));
route("POST", "/shop/seller/products", ({ w, body }) => {
  const p: S["Product"] = { id: newId(), seller_id: ME, seller_name: user(w, ME).display_name, title: String(body.title ?? ""), description: String(body.description ?? ""), category: body.category ?? "other", sku: body.sku ?? null, price: body.price, stock: body.stock ?? 1, images: [], status: "in_review", reject_reason: null, sold: 0, created_at: iso(), updated_at: iso(), published_at: null };
  w.products.push(p);
  return [201, p];
});
route("GET", "/shop/cart", ({ w }) => cartOut(w));
route("PUT", "/shop/cart/{id}", ({ w, params, body }) => {
  product(w, params.id);
  const q = Number(body.quantity ?? 0);
  w.cart = w.cart.filter((l) => l.product !== params.id);
  if (q > 0) w.cart.push({ product: params.id, quantity: q });
  return cartOut(w);
});
route("GET", "/shop/orders", ({ w, query }) => page(w.orders, query));
route("POST", "/shop/orders", ({ w, body }) => {
  const lines = w.cart.filter((l) => product(w, l.product).seller_id === body.seller_id);
  if (!lines.length) throw new HttpError(422, "Your cart has nothing from this seller");
  const items: S["OrderItem"][] = lines.map((l) => {
    const p = product(w, l.product);
    return { product_id: p.id, title: p.title, image_url: p.images[0]?.url ?? null, price: p.price, quantity: l.quantity };
  });
  const total = items.reduce((a, i) => a + i.price.minor_units * i.quantity, 0);
  const o: S["Order"] = {
    id: newId(),
    buyer_id: ME,
    seller_id: String(body.seller_id),
    seller_name: product(w, lines[0]!.product).seller_name,
    status: "paid",
    total: { currency: items[0]!.price.currency, minor_units: total },
    address: body.address,
    checkout_url: null,
    carrier: null,
    tracking_number: null,
    cancel_reason: null,
    items,
    created_at: iso(),
    paid_at: iso(),
    shipped_at: null,
    delivered_at: null,
    closed_at: null,
  };
  w.orders.unshift(o);
  w.cart = w.cart.filter((l) => !lines.includes(l));
  // The seller ships it a little later.
  setTimeout(() => {
    if (o.status !== "paid") return;
    o.status = "shipped";
    o.shipped_at = iso();
    o.carrier = "Demo Post";
    o.tracking_number = "LOOP" + o.id.slice(-6).toUpperCase();
  }, 8000);
  return [201, o];
});
route("GET", "/shop/orders/{id}", ({ w, params }) => order(w, params.id));
route("POST", "/shop/orders/{id}/cancel", ({ w, params, body }) => Object.assign(order(w, params.id), { status: "cancelled", cancel_reason: body.reason ?? "Cancelled", closed_at: iso() }));
route("POST", "/shop/orders/{id}/received", ({ w, params }) => Object.assign(order(w, params.id), { status: "delivered", delivered_at: iso() }));
route("POST", "/shop/orders/{id}/return", ({ w, params, body }) => {
  const o = order(w, params.id);
  o.return = { status: "approved", reason: body.reason, details: body.details ?? "", seller_note: "Approved (demo)", carrier: null, tracking_number: null, created_at: iso(), updated_at: iso() };
  return o;
});
route("POST", "/shop/orders/{id}/return/shipment", ({ w, params, body }) => {
  const o = order(w, params.id);
  if (o.return) Object.assign(o.return, { status: "shipped_back", carrier: body.carrier, tracking_number: body.tracking_number, updated_at: iso() });
  return o;
});
route("GET", "/shop/pins/{type}/{id}", ({ w, params }) => w.pins.find((p) => p.target_type === params.type && p.target_id === params.id) ?? (() => { throw notFound(); })());
route("PUT", "/shop/pins/{type}/{id}", ({ w, params, body }) => {
  w.pins = w.pins.filter((p) => !(p.target_type === params.type && p.target_id === params.id));
  const pin: S["ProductPin"] = { target_type: params.type as S["PinTarget"], target_id: params.id, product: product(w, String(body.product_id)), pinned_at: iso() };
  w.pins.push(pin);
  return pin;
});
route("DELETE", "/shop/pins/{type}/{id}", ({ w, params }) => void (w.pins = w.pins.filter((p) => !(p.target_type === params.type && p.target_id === params.id))));

// ---- settings, wellbeing, family ----
route("GET", "/settings", ({ w }) => ({ settings: w.settings, effective: w.settings }) satisfies S["AccountSettings"]);
route("PUT", "/settings", ({ w, body }) => {
  const was = w.settings.privacy.private_account;
  w.settings = body as S["Settings"];
  const now = w.settings.privacy.private_account;
  // Going private: the sample people who do not follow you yet ask to.
  // Going public lets everyone waiting in.
  if (now && !was) for (const u of w.users) if (u.id !== ME && !follows(w, u.id, ME) && !w.blocked.has(u.id)) w.requests.add(u.id);
  if (!now) for (const id of [...w.requests]) letIn(w, id);
  return { settings: w.settings, effective: w.settings } satisfies S["AccountSettings"];
});
route("GET", "/wellbeing/usage", ({ w }) => screenTime(w));
route("PUT", "/wellbeing/usage/{day}", ({ w, params, body }) => void (w.usage[params.day] = Math.max(w.usage[params.day] ?? 0, Number(body.seconds ?? 0))));
function screenTime(w: DemoWorld): S["ScreenTime"] {
  const now = Date.now();
  const days = [...Array(7)].map((_, i) => {
    const day = new Date(now - (6 - i) * 86_400_000).toISOString().slice(0, 10);
    return { day, seconds: w.usage[day] ?? 0 };
  });
  const avg = (xs: number[]) => Math.round(xs.reduce((a, x) => a + x, 0) / Math.max(1, xs.length) / 60);
  const lastWeek = [...Array(7)].map((_, i) => w.usage[new Date(now - (13 - i) * 86_400_000).toISOString().slice(0, 10)] ?? 0);
  return { days, this_week_average: avg(days.map((d) => d.seconds)), last_week_average: avg(lastWeek), daily_limit_minutes: w.settings.wellbeing.daily_limit_minutes };
}
route("POST", "/family/invites", () => [201, { code: "LOOP-4821", expires_at: iso(Date.now() + 86_400_000) } satisfies S["FamilyInvite"]]);
route("GET", "/family/links", ({ w }) => w.family);
route("POST", "/family/links", () => {
  throw new HttpError(422, "Family pairing needs a second account; not available in the demo");
});
route("DELETE", "/family/links/{id}", ({ w, params }) => void (w.family.teens = w.family.teens.filter((t) => t.teen_id !== params.id)));
route("PUT", "/family/links/{id}/controls", ({ w, params, body }) => {
  const l = w.family.teens.find((t) => t.teen_id === params.id);
  if (!l) throw notFound();
  l.controls = body as S["FamilyControls"];
  return l;
});
route("GET", "/family/links/{id}/usage", ({ w }) => screenTime(w));

// ---- the fetch entry point ----
function json(status: number, body: unknown): Response {
  if (status === 204 || body === undefined) return new Response(null, { status: status === 200 ? 204 : status });
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": status >= 400 ? "application/problem+json" : "application/json" } });
}

/** A picture as an address <Image> can show. */
function dataUrl(picture: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result));
    r.onerror = () => reject(r.error);
    r.readAsDataURL(picture);
  });
}

/**
 * A fetch() that answers Loop API calls from the demo world. Anything not
 * under the demo origin goes to the real fetch.
 */
export async function demoFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  const req = input instanceof Request ? input : new Request(String(input), init);
  const url = new URL(req.url);
  if (url.origin !== DEMO_ORIGIN) return realFetch(input, init);
  const w = await getWorld();
  await new Promise((r) => setTimeout(r, 80)); // feels like a network
  if (url.pathname.startsWith("/upload/")) return new Response(null, { status: 200 });
  if (url.pathname.startsWith("/signup/")) return new Response(null, { status: 204 });
  const path = url.pathname.replace(/^\/v1/, "");
  const method = req.method.toUpperCase();
  let body: unknown = {};
  try {
    if (req.headers.get("Content-Type")?.startsWith("image/")) body = await dataUrl(await req.blob());
    else {
      const text = method === "GET" || method === "DELETE" ? "" : await req.text();
      body = text ? JSON.parse(text) : {};
    }
  } catch {
    body = {};
  }
  tick(w);
  for (const r of routes) {
    if (r.method !== method) continue;
    const m = r.re.exec(path);
    if (!m) continue;
    const params = { id: "", vid: "", type: "", day: "", ...Object.fromEntries(r.keys.map((k, i) => [k, decodeURIComponent(m[i + 1] ?? "")])) };
    try {
      const out = r.fn({ method, path, query: url.searchParams, body, params, w });
      if (Array.isArray(out) && typeof out[0] === "number" && out.length === 2) return json(out[0], out[1]);
      return out === undefined ? json(204, undefined) : json(200, out);
    } catch (e) {
      const status = e instanceof HttpError ? e.status : 500;
      const title = e instanceof Error ? e.message : "Demo error";
      return json(status, { type: "about:blank", title, status, detail: title });
    }
  }
  return json(404, { type: "about:blank", title: "Not in the demo", status: 404, detail: `The demo has no ${method} ${path}` });
}

/** Routes every fetch() to the demo origin through demoFetch (demo builds only). */
export function installDemoFetch(): void {
  globalThis.fetch = demoFetch as typeof globalThis.fetch;
  warmDemo();
}
