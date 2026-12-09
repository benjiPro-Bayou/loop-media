// Sample content from the Loop design, shown only in test builds
// (config.previewData) on screens whose API is not built yet, so testers can
// review the full UI. Every screen that shows it also shows a "Preview"
// label. Each export is replaced by a real API call as the backend lands;
// release builds show the empty state instead.
import { config } from "./config";
import type { IconName } from "../components/ui";

export const preview = config.previewData;

/** Returns the sample when previews are on, otherwise the empty value. */
export function sample<T>(value: T, empty: T): T {
  return preview ? value : empty;
}

export const interests = ["Comedy", "Food", "Dance", "Gaming", "Travel", "Beauty", "Sports", "Music", "DIY", "Pets", "Fashion", "Science", "Fitness", "Art", "Cars", "Books", "Anime", "Outdoors"];

export const reportReasons: [string, IconName][] = [
  ["Violence or dangerous acts", "warning"],
  ["Harassment or bullying", "sentiment-dissatisfied"],
  ["Hate speech", "record-voice-over"],
  ["Nudity or sexual content", "no-adult-content"],
  ["Minor safety", "child-care"],
  ["Self-harm or suicide", "healing"],
  ["Misinformation", "fact-check"],
  ["Spam or scams", "report"],
  ["Intellectual property", "copyright"],
  ["Something else", "more-horiz"],
];

export const reportSubs: Record<string, string[]> = {
  "Violence or dangerous acts": ["Graphic violence", "Dangerous challenge or stunt", "Threats of violence", "Animal cruelty"],
  "Harassment or bullying": ["Targets me", "Targets someone I know", "Targets a public figure", "Encourages others to pile on"],
  "Hate speech": ["Attacks a protected group", "Hateful symbols or slurs", "Harmful stereotypes", "Denies a violent event"],
  "Nudity or sexual content": ["Nudity", "Sexual activity", "Sexual solicitation", "Involves someone under 18"],
  "Minor safety": ["Sexualizes a minor", "A child may be in danger", "Grooming or contact attempt", "User seems under 13"],
  "Self-harm or suicide": ["Someone may be at risk now", "Promotes self-harm", "Eating disorder content", "Suicide content"],
  Misinformation: ["Health or medical", "Elections or civic process", "Manipulated media or deepfake", "Harmful conspiracy"],
  "Spam or scams": ["Fake giveaway or money scam", "Fake likes or followers", "Phishing link", "Impersonation for profit"],
  "Intellectual property": ["Uses my copyrighted content", "Trademark misuse", "Counterfeit goods", "Uses music I own"],
  "Something else": ["Misleading ad", "Regulated goods", "Shares private information", "Other"],
};

export interface MyReport {
  u: string;
  reason: string;
  d: string;
  status: "In review" | "Action taken" | "Closed";
}
export const myReports: MyReport[] = [
  { u: "nadia.jpg", reason: "Harassment or bullying", d: "Submitted today, 8:31 PM", status: "In review" },
  { u: "quickcash.tips", reason: "Spam or scams", d: "Dec 2 · Video removed", status: "Action taken" },
  { u: "lena.p", reason: "Misinformation", d: "Nov 27 · No violation found", status: "Closed" },
];

export const friends = ["Theo", "Priya", "Kai", "Lena", "Omar"];

export const trends = [
  { tag: "onepandinner", sub: "Trending hashtag", views: "84.2M" },
  { tag: "roomglowup", sub: "Trending hashtag", views: "41.7M" },
  { tag: "Golden Hour — Lowtide", sub: "Trending sound", views: "212K videos" },
];

export const results = [
  { t: "10 minute lemon pasta, one pan", u: "nadia.jpg", v: "2.1M", l: "248K" },
  { t: "pasta water is the secret, here is why", u: "chef.amari", v: "904K", l: "61K" },
  { t: "budget pasta for the week: $12", u: "devin_r", v: "412K", l: "33K" },
  { t: "cacio e pepe without clumps", u: "mara.k", v: "1.4M", l: "120K" },
];

export const sounds = [
  { t: "Golden Hour", a: "Lowtide", d: "0:30", uses: "212K videos" },
  { t: "Saturday Static", a: "Mono Club", d: "0:45", uses: "88K videos" },
  { t: "original sound", a: "nadia.jpg", d: "0:22", uses: "14K videos" },
  { t: "Paper Planes (slowed)", a: "June Ash", d: "1:00", uses: "1.1M videos" },
  { t: "Kitchen Floor", a: "The Soft Lights", d: "0:38", uses: "46K videos" },
  { t: "Night Bus", a: "Ravi K", d: "0:52", uses: "9K videos" },
];

export const activitySummary: { i: IconName; n: string; s: string; c: string; bg: string; to: string }[] = [
  { i: "group", n: "New followers", s: "priya.s started following you", c: "12", bg: "#7fcfe0", to: "/activity?f=Followers" },
  { i: "notifications", n: "Activity", s: "devin_r liked your comment", c: "48", bg: "#ff6367", to: "/activity" },
  { i: "inbox", n: "System notifications", s: "Your video is now eligible for Shop", c: "1", bg: "#f4f2ee", to: "/activity?f=System" },
];

export interface Chat {
  id: string;
  n: string;
  m: string;
  t: string;
  unread: boolean;
}
export const chats: Chat[] = [
  { id: "theo", n: "Theo Okafor", m: "you bring the parmesan", t: "8:14 PM", unread: false },
  { id: "priya", n: "Priya Shah", m: "Sent a video", t: "7:02 PM", unread: true },
  { id: "kai", n: "Kai Builds", m: "going live at 9, come through", t: "5:40 PM", unread: true },
  { id: "lena", n: "Lena Park", m: "haha that’s exactly my landlord", t: "Tue", unread: false },
];

export interface DmMessage {
  id: string;
  mine: boolean;
  text?: string;
  video?: { u: string; caption: string };
}
export const thread: DmMessage[] = [
  { id: "1", mine: false, text: "did you see this one" },
  { id: "2", mine: false, video: { u: "nadia.jpg", caption: "one pan, ten minutes…" } },
  { id: "3", mine: true, text: "making this tomorrow, no question" },
  { id: "4", mine: true, text: "you bring the parmesan" },
];

export type NotifKind = "Likes" | "Comments" | "Mentions" | "Followers";
export const notifs: { n: string; t: string; time: string; i: IconName; bg: string; kind: NotifKind; follow: boolean }[] = [
  { n: "mara.k", t: "and 2,401 others liked your video.", time: "2m", i: "favorite", bg: "#ff6367", kind: "Likes", follow: false },
  { n: "priya.s", t: "started following you.", time: "14m", i: "person-add", bg: "#7fcfe0", kind: "Followers", follow: true },
  { n: "devin_r", t: "commented: “the before/after is wild”", time: "32m", i: "chat-bubble", bg: "#c4f252", kind: "Comments", follow: false },
  { n: "ottilie", t: "mentioned you in a comment.", time: "1h", i: "alternate-email", bg: "#c4f252", kind: "Mentions", follow: false },
  { n: "jun.eats", t: "Stitched your video.", time: "3h", i: "content-cut", bg: "#f4f2ee", kind: "Comments", follow: false },
  { n: "Lena Park", t: "started following you.", time: "5h", i: "person-add", bg: "#7fcfe0", kind: "Followers", follow: true },
];

export const grid = [
  { v: "412K", pin: true },
  { v: "96.4K", pin: false },
  { v: "188K", pin: false },
  { v: "23.1K", pin: false },
  { v: "61.0K", pin: false },
  { v: "8,902", pin: false },
];

export const profileStats = { following: "214", followers: "48.6K", likes: "1.3M", bio: "furniture flips & small-space fixes · Oakland" };
export const creator = {
  handle: "nadia.jpg",
  name: "Nadia Jiménez",
  following: "87",
  followers: 1204118,
  likes: "24.9M",
  bio: "one-pan dinners for tired people 🍝",
  link: "nadiacooks.co/book",
  playlists: ["Weeknight (24)", "Desserts (11)"],
};

export const liveChat = [
  { n: "theo", t: "what wood is that?" },
  { n: "lena.p", t: "joined" },
  { n: "omar", t: "the joinery is so clean" },
  { n: "devin_r", t: "how long did the sanding take" },
];
export const gifts: { n: string; p: number | null; i: IconName; c: string }[] = [
  { n: "Rose", p: 1, i: "local-florist", c: "#ff6367" },
  { n: "Coffee", p: 5, i: "coffee", c: "#e0b07a" },
  { n: "Star", p: 20, i: "star", c: "#f2c94c" },
  { n: "Rocket", p: 99, i: "rocket-launch", c: "#c4f252" },
  { n: "More", p: null, i: "redeem", c: "#f4f2ee" },
];

export const kpis = [
  { n: "Video views", v: "1.24M", d: "+18.2%", up: true },
  { n: "Profile views", v: "41.9K", d: "+6.4%", up: true },
  { n: "Likes", v: "96.1K", d: "+11.0%", up: true },
  { n: "Net followers", v: "+2,318", d: "−3.1%", up: false },
];
export const viewBars: [string, number][] = [["M", 40], ["T", 52], ["W", 38], ["T", 70], ["F", 100], ["S", 84], ["S", 61]];
export const topPosts = ["412K", "188K", "96.4K"];
export const screenBars: [string, number][] = [["M", 70], ["T", 55], ["W", 90], ["T", 60], ["F", 100], ["S", 80], ["S", 45]];
export const filteredKeywords = ["spoilers", "prank", "diet", "crypto", "horror", "#asmr"];
export const topics: [string, 1 | 2 | 3][] = [["Food & cooking", 3], ["DIY & home", 3], ["Comedy", 2], ["Gaming", 1], ["News & politics", 1]];
