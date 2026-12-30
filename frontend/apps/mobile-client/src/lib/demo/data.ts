import type { Schemas } from "@loop/api-client";
import type { DemoMedia } from "./assets";

// The demo build's sample world: people, videos, comments, messages, LIVE
// streams, coins and a small shop. It lives in memory and starts fresh each
// time the app opens. Names and captions match infra/compose/seed.sh so the
// demo looks like a seeded development stack.

type S = Schemas;

/** Deterministic UUID for sample records: kind (1 hex digit) and number. */
export function uid(kind: number, n: number): string {
  return `00000000-0000-4000-8${kind.toString(16)}00-${n.toString(16).padStart(12, "0")}`;
}
let seq = 0;
/** A new UUID for records made while the demo runs. */
export function newId(): string {
  seq += 1;
  return `d0000000-0000-4000-8000-${(Date.now() % 1e9).toString(16).padStart(8, "0")}${seq.toString(16).padStart(4, "0")}`;
}

export const ME = uid(1, 0);
const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

export type DemoUser = S["User"] & {
  followers: number;
  following: number;
  likes: number;
};

export interface DemoWorld {
  start: number;
  media: DemoMedia;
  users: DemoUser[];
  videos: S["Video"][];
  /** Base like/comment/save counts that make the numbers look lived-in. */
  base: Record<string, { likes: number; saves: number }>;
  liked: Set<string>;
  saved: Set<string>;
  /** Who reposted what, latest first. */
  reposts: { user: string; video: string }[];
  /** "follower>followee" pairs. */
  follows: Set<string>;
  blocked: Set<string>;
  /** People whose new videos the demo user hears about. */
  notified: Set<string>;
  /** People waiting to follow the demo user while the account is private. */
  requests: Set<string>;
  comments: S["Comment"][];
  notifications: S["Notification"][];
  conversations: S["Conversation"][];
  messages: S["Message"][];
  sounds: S["Sound"][];
  playlists: (S["Playlist"] & { videos: string[] })[];
  tickets: S["SupportTicketDetail"][];
  reports: S["Report"][];
  appeals: S["Appeal"][];
  streams: S["LiveStream"][];
  chat: S["LiveChatMessage"][];
  battles: S["LiveBattle"][];
  coins: number;
  transactions: S["CoinTransaction"][];
  purchases: S["CoinPurchase"][];
  products: S["Product"][];
  cart: { product: string; quantity: number }[];
  orders: S["Order"][];
  pins: S["ProductPin"][];
  settings: S["Settings"];
  usage: Record<string, number>;
  family: S["Family"];
  /** Local file URIs of videos posted in the demo, by video id. */
  uploads: Record<string, string>;
}

const iso = (t: number) => new Date(t).toISOString();

/** A comment with nothing done to it yet. */
export function newComment(c: Pick<S["Comment"], "id" | "video_id" | "author_id" | "body" | "created_at"> & Partial<S["Comment"]>): S["Comment"] {
  return { parent_id: null, edited_at: null, likes_count: 0, replies_count: 0, liked: false, pinned: false, ...c };
}

const people: [string, string, string, number, number, number][] = [
  ["loop.tester", "You (demo)", "Trying out Loop. Everything here is sample data.", 128, 96, 2400],
  ["maya.okafor", "Maya Okafor", "City walks, food and slow mornings ☕", 48_200, 312, 1_200_000],
  ["leo.martins", "Leo Martins", "Skating every day until I land it", 21_900, 540, 640_000],
  ["ana.silva", "Ana Silva", "Watercolour, sketchbooks, colour theory", 87_400, 201, 2_300_000],
  ["kenji.watanabe", "Kenji Watanabe", "Plants, trains and tiny apartments", 15_300, 188, 410_000],
  ["selam.tesfaye", "Selam Tesfaye", "አዲስ አበባ · coffee and street food", 9_800, 402, 150_000],
  ["chef.amari", "Chef Amari", "One pan, ten minutes", 132_000, 90, 4_100_000],
  ["nadia.jpg", "Nadia", "photos that move", 5_400, 610, 72_000],
];

const captions: [number, string, number][] = [
  [1, "Morning light over the harbour, shot on a 15-minute walk #citywalk", 0],
  [1, "Three-ingredient flatbread that actually works #cooking", 1],
  [6, "Trying the viral pasta so you don't have to #food", 7],
  [2, "Kickflip progress, week 6. Still landing primo #skate", 2],
  [2, "Rainy session at the bowl #skate #rain", 5],
  [2, "How I clean my bearings in 60 seconds #howto", 2],
  [3, "Watercolour sky in four layers #art #watercolor", 3],
  [3, "Sketchbook tour, autumn edition #sketchbook", 7],
  [3, "Mixing greens without buying green paint #art", 4],
  [4, "Tiny apartment, big plants: my shelf setup #plants", 4],
  [4, "Repotting a 10-year-old monstera #plants #diy", 4],
  [4, "Night train from Osaka, window seat #travel", 5],
  [5, "የቡና ሥነ ሥርዓት በቤታችን፣ ጀበና እና ፈንዲሻ #ቡና #coffee", 6],
  [1, "ቀላል የሽሮ ወጥ አሰራር በ15 ደቂቃ #ምግብ", 1],
  [2, "በአዲስ አበባ መንገዶች ላይ ስኬት ቦርድ #skate #አዲስአበባ", 2],
  [3, "የኢትዮጵያ ባህላዊ ቀለሞች በውሃ ቀለም #ስዕል", 3],
  [4, "Bunaa aadaa Oromoo, ganama Finfinnee keessatti #bunaa", 6],
  [5, "Magaalaa Adaamaa keessa deemsa galgalaa #imala", 0],
  [7, "Golden hour from the rooftop, no filter #goldenhour", 7],
  [0, "My first Loop! Testing the demo #hello", 0],
];

const lines = ["This is so good", "Saving this for later", "How long did this take?", "The colours here!", "Okay I need to try this", "Underrated post", "Wait, do a part two", "Love the sound on this one", "ይህ በጣም ያምራል 😍", "Baay'ee bareeda!"];

export function playbackFor(media: DemoMedia, clip: number, uri?: string): S["Playback"] {
  const c = clip % media.clips.length;
  return { hls_url: uri ?? media.clips[c]!, thumbnail_url: media.thumbs[c]!, duration_ms: 6000, width: 540, height: 960 };
}

export function createWorld(media: DemoMedia): DemoWorld {
  const now = Date.now();
  const users: DemoUser[] = people.map(([handle, display_name, bio, followers, following, likes], i) => ({
    id: uid(1, i),
    handle,
    display_name,
    bio,
    link: i === 1 ? "https://example.com/maya" : null,
    created_at: iso(now - (400 - i * 20) * DAY),
    followers,
    following,
    likes,
  }));
  const videos: S["Video"][] = captions.map(([u, caption, clip], i) => {
    const t = now - (i * 5 + 1) * HOUR - (i % 3) * 17 * MIN;
    return {
      id: uid(2, i),
      creator_id: uid(1, u),
      state: "published",
      caption,
      created_at: iso(t - 2 * MIN),
      published_at: iso(t),
      playback: playbackFor(media, clip),
      audience: "everyone",
      allow_comments: true,
      allow_duet: true,
      sound_id: uid(5, i % 6),
    };
  });
  const base: DemoWorld["base"] = {};
  videos.forEach((v, i) => (base[v.id] = { likes: 180 + ((i * 7919) % 24_000), saves: 12 + ((i * 131) % 900) }));

  const comments: S["Comment"][] = [];
  videos.forEach((v, vi) => {
    for (let k = 0; k < 2 + (vi % 4); k++) {
      const author = uid(1, 1 + ((vi + k + 1) % 7));
      if (author === v.creator_id) continue;
      const at = Date.parse(v.published_at!) + (k + 1) * 9 * MIN;
      const c = newComment({ id: uid(3, vi * 10 + k), video_id: v.id, author_id: author, body: lines[(vi + k) % lines.length]!, created_at: iso(at), likes_count: (vi * 13 + k * 29) % 90 });
      comments.push(c);
      // The creator answers the first comment on every other video.
      if (k === 0 && vi % 2 === 0) comments.push(newComment({ id: uid(3, 500 + vi), video_id: v.id, author_id: v.creator_id, parent_id: c.id, body: "Thank you! 🙏", created_at: iso(at + 4 * MIN), likes_count: vi % 5 }));
    }
  });

  const follows = new Set<string>();
  for (let a = 0; a < 8; a++) for (let b = 1; b < 8; b++) if (a !== b && (a + b) % 3 !== 0) follows.add(`${uid(1, a)}>${uid(1, b)}`);
  for (const a of [1, 2, 3, 5, 6]) follows.add(`${uid(1, a)}>${ME}`);

  const n = (i: number, kind: S["NotificationKind"], actor: number, video: number | null, minsAgo: number, read: boolean): S["Notification"] => ({
    id: uid(4, i),
    kind,
    actor_id: uid(1, actor),
    video_id: video === null ? null : uid(2, video),
    comment_id: null,
    report_id: null,
    ticket_id: null,
    appeal_id: null,
    status: "",
    read,
    created_at: iso(now - minsAgo * MIN),
  });
  const notifications = [
    n(1, "like", 1, 19, 4, false),
    n(2, "follow", 3, null, 18, false),
    n(3, "comment", 2, 19, 42, false),
    n(4, "like", 5, 19, 95, true),
    n(5, "mention", 4, 11, 180, true),
    n(6, "follow", 6, null, 300, true),
    n(7, "like", 7, 19, 1440, true),
  ];
  notifications[2]!.comment_id = uid(3, 999);
  comments.push(newComment({ id: uid(3, 999), video_id: uid(2, 19), author_id: uid(1, 2), body: "Welcome to Loop! 🛹", created_at: iso(now - 42 * MIN), likes_count: 6 }));

  const conv = (i: number, other: number, request: boolean): S["Conversation"] => ({ id: uid(6, i), other_user_id: uid(1, other), request, unread: i !== 2, updated_at: iso(now) });
  const conversations = [conv(1, 1, false), conv(2, 3, false), conv(3, 4, false), conv(4, 7, true)];
  const msgs: [number, number, string, number][] = [
    [1, 1, "Hey! Did you see the harbour video?", 60],
    [1, 0, "Yes, the light was amazing", 55],
    [1, 1, "Next walk is Saturday morning, come along 🙂", 12],
    [2, 0, "How do you get skies that soft?", 300],
    [2, 3, "Wet on wet, then lift with a dry brush", 290],
    [3, 4, "ቡና ልጠጣ ነው፣ ትመጣለህ?", 30],
    [4, 7, "Hi! Can I use your clip in my compilation?", 8],
  ];
  const messages: S["Message"][] = msgs.map(([c, from, body, ago], i) => ({ id: uid(7, i), conversation_id: uid(6, c), sender_id: uid(1, from), body, created_at: iso(now - ago * MIN) }));
  for (const c of conversations) {
    const last = messages.filter((m) => m.conversation_id === c.id).at(-1);
    if (last) {
      c.last_message = last;
      c.updated_at = last.created_at;
    }
  }

  const soundNames: [string, number][] = [
    ["Golden Hour", 7],
    ["Saturday Static", 2],
    ["original sound", 1],
    ["Paper Planes (slowed)", 3],
    ["Kitchen Floor", 6],
    ["Night Bus", 4],
  ];
  const sounds: S["Sound"][] = soundNames.map(([title, owner], i) => ({
    id: uid(5, i),
    owner_id: uid(1, owner),
    source_video_id: uid(2, i),
    title,
    duration_ms: 30_000 + i * 7000,
    video_count: 1200 + i * 3311,
    audio_url: media.clips[i % media.clips.length],
    created_at: iso(now - (30 + i) * DAY),
  }));

  const streams: S["LiveStream"][] = [
    { id: uid(8, 1), creator_id: uid(1, 1), title: "Coffee ceremony, come say hi ☕", topic: "Food", status: "live", created_at: iso(now - 25 * MIN), started_at: iso(now - 24 * MIN), ended_at: null, stop_reason: "", viewers: 214, peak_viewers: 260, followers_only: false, playback: { hls_url: media.clips[6]! } },
    { id: uid(8, 2), creator_id: uid(1, 2), title: "Skate park session", topic: "Sports", status: "live", created_at: iso(now - 50 * MIN), started_at: iso(now - 48 * MIN), ended_at: null, stop_reason: "", viewers: 88, peak_viewers: 140, followers_only: false, playback: { hls_url: media.clips[2]! } },
    { id: uid(8, 3), creator_id: uid(1, 3), title: "Painting a sunset live", topic: "Art", status: "live", created_at: iso(now - 10 * MIN), started_at: iso(now - 9 * MIN), ended_at: null, stop_reason: "", viewers: 1031, peak_viewers: 1100, followers_only: false, playback: { hls_url: media.clips[3]! } },
  ];
  const chat: S["LiveChatMessage"][] = streams.flatMap((s, si) =>
    [0, 1, 2, 3].map((k) => ({ id: uid(9, si * 10 + k), stream_id: s.id, author_id: uid(1, 2 + ((si + k) % 6)), body: ["hello from Addis 👋", "love this", "what brush is that?", "🔥🔥🔥"][k]!, created_at: iso(now - (8 - k * 2) * MIN) })),
  );

  const money = (currency: string, minor: number): S["Money"] => ({ currency, minor_units: minor });
  const product = (i: number, title: string, category: S["ProductCategory"], price: number, seller: number, clip: number): S["Product"] => ({
    id: uid(10, i),
    seller_id: uid(1, seller),
    seller_name: people[seller]![1],
    title,
    description: `${title}. Sample product in the Loop demo; nothing is charged or shipped.`,
    category,
    sku: null,
    price: money("ETB", price),
    stock: 25,
    images: [{ id: uid(11, i), url: media.thumbs[clip]! }],
    status: "live",
    reject_reason: null,
    sold: 40 + i * 13,
    created_at: iso(now - 20 * DAY),
    updated_at: iso(now - 2 * DAY),
    published_at: iso(now - 19 * DAY),
  });
  const products = [
    product(1, "Hand-painted jebena", "kitchen", 85_000, 5, 6),
    product(2, "Watercolour starter set", "crafts", 120_000, 3, 3),
    product(3, "Skate bearings (8 pack)", "sports", 64_000, 2, 2),
    product(4, "Monstera cutting", "home", 30_000, 4, 4),
    product(5, "One-pan cookbook", "books", 95_000, 6, 1),
    product(6, "Loop tote bag", "fashion", 45_000, 1, 0),
  ];

  return {
    start: now,
    media,
    users,
    videos,
    base,
    liked: new Set([uid(2, 0), uid(2, 6)]),
    saved: new Set([uid(2, 1)]),
    reposts: [
      { user: uid(1, 1), video: uid(2, 6) },
      { user: uid(1, 2), video: uid(2, 11) },
      { user: uid(1, 3), video: uid(2, 9) },
      { user: uid(1, 5), video: uid(2, 1) },
    ],
    follows,
    blocked: new Set(),
    notified: new Set(),
    requests: new Set(),
    comments,
    notifications,
    conversations,
    messages,
    sounds,
    playlists: [{ id: uid(12, 1), owner_id: ME, name: "Recipes to try", video_count: 3, created_at: iso(now - 5 * DAY), videos: [uid(2, 1), uid(2, 2), uid(2, 13)] }],
    tickets: [
      {
        id: uid(13, 1),
        number: 1042,
        subject: "How do I change my username?",
        category: "account",
        channel: "app",
        status: "solved",
        created_at: iso(now - 3 * DAY),
        updated_at: iso(now - 3 * DAY + 2 * HOUR),
        messages: [
          { id: uid(14, 1), from_agent: false, body: "How do I change my username?", created_at: iso(now - 3 * DAY) },
          { id: uid(14, 2), from_agent: true, body: "Hi! Go to Settings, Account, Username. You can change it once every 30 days.", created_at: iso(now - 3 * DAY + 2 * HOUR) },
        ],
      },
    ],
    reports: [],
    appeals: [],
    streams,
    chat,
    battles: [],
    coins: 700,
    transactions: [
      { id: uid(15, 1), kind: "purchase", coins: 700, reference: uid(16, 1), created_at: iso(now - 2 * DAY) },
    ],
    purchases: [],
    products,
    cart: [],
    orders: [],
    pins: [{ target_type: "videos", target_id: uid(2, 12), product: products[0]!, pinned_at: iso(now - DAY) }],
    settings: {
      privacy: { private_account: false, suggest_account: true, comments: "everyone", mentions: "everyone", duet: "everyone", stitch: "everyone", downloads: true, direct_messages: "everyone", liked_videos_public: false },
      notifications: { likes: true, comments: true, new_followers: true, mentions: true, direct_messages: true, live: true, quiet_hours: "off", weekly_summary: true },
      content: { restricted_mode: false, keywords: [], languages: ["en", "am"], topics: {} },
      interests: ["Food", "Travel", "Art"],
      wellbeing: { daily_limit_minutes: 0, sleep_reminder: false, break_reminder: false },
    },
    usage: Object.fromEntries([...Array(14)].map((_, i) => [iso(now - i * DAY).slice(0, 10), 1200 + ((i * 937) % 3600)])),
    family: { teens: [] },
    uploads: {},
  };
}
