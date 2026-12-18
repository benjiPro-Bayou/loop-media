import { usePref } from "./prefs";

// App language (ADR 0056). English is the source; Amharic covers the
// everyday screens first (tabs, feed, settings, language). A missing key
// falls back to English, so screens can move over one at a time. The
// Amharic text needs review by a native speaker before launch (OQ-FY2).
export type AppLanguage = "en" | "am";

export const APP_LANGUAGES: { code: AppLanguage; name: string }[] = [
  { code: "en", name: "English" },
  { code: "am", name: "አማርኛ" },
];

const en = {
  "tab.home": "Home",
  "tab.discover": "Discover",
  "tab.inbox": "Inbox",
  "tab.me": "Me",
  "tab.post": "Post a video",
  "feed.following": "Following",
  "feed.forYou": "For You",
  "feed.emptyFollowing": "Nothing from people you follow yet",
  "feed.emptyFollowingDetail": "Follow creators from For You and their new videos show up here.",
  "feed.goForYou": "Go to For You",
  "settings.title": "Settings and privacy",
  "settings.account": "Account",
  "settings.contentDisplay": "Content & display",
  "settings.support": "Support",
  "settings.language": "Language",
  "settings.notifications": "Notifications",
  "settings.contentPrefs": "Content preferences",
  "settings.logout": "Log out",
  "language.title": "Language",
  "language.app": "App language",
  "language.appSub": "The words on Loop's buttons and screens",
  "language.videos": "Video languages",
  "language.videosSub": "For You shows videos in these languages first",
  "language.videosDefault": "Not chosen: For You uses the usual languages where you live",
} as const;

export type MessageKey = keyof typeof en;

const am: Partial<Record<MessageKey, string>> = {
  "tab.home": "መነሻ",
  "tab.discover": "ያስሱ",
  "tab.inbox": "መልዕክቶች",
  "tab.me": "እኔ",
  "tab.post": "ቪዲዮ ይለጥፉ",
  "feed.following": "የሚከተሏቸው",
  "feed.forYou": "ለእርስዎ",
  "feed.emptyFollowing": "ከሚከተሏቸው ሰዎች እስካሁን ምንም የለም",
  "feed.emptyFollowingDetail": "ከ«ለእርስዎ» ፈጣሪዎችን ይከተሉ፤ አዳዲስ ቪዲዮዎቻቸው እዚህ ይታያሉ።",
  "feed.goForYou": "ወደ «ለእርስዎ» ይሂዱ",
  "settings.title": "ቅንብሮች እና ግላዊነት",
  "settings.account": "መለያ",
  "settings.contentDisplay": "ይዘት እና ማሳያ",
  "settings.support": "ድጋፍ",
  "settings.language": "ቋንቋ",
  "settings.notifications": "ማሳወቂያዎች",
  "settings.contentPrefs": "የይዘት ምርጫዎች",
  "settings.logout": "ውጣ",
  "language.title": "ቋንቋ",
  "language.app": "የመተግበሪያው ቋንቋ",
  "language.appSub": "በLoop አዝራሮች እና ገጾች ላይ ያሉ ቃላት",
  "language.videos": "የቪዲዮ ቋንቋዎች",
  "language.videosSub": "«ለእርስዎ» በእነዚህ ቋንቋዎች ያሉ ቪዲዮዎችን አስቀድሞ ያሳያል",
  "language.videosDefault": "አልተመረጠም፤ «ለእርስዎ» በሚኖሩበት አካባቢ የተለመዱ ቋንቋዎችን ይጠቀማል",
};

const dictionaries: Record<AppLanguage, Partial<Record<MessageKey, string>>> = { en, am };

/** The language to start in: Amharic when the phone is set to it. */
export function deviceLanguage(): AppLanguage {
  try {
    return Intl.DateTimeFormat().resolvedOptions().locale.toLowerCase().startsWith("am") ? "am" : "en";
  } catch {
    return "en";
  }
}

/** translate returns key's text in lang, or the English text. */
export function translate(lang: AppLanguage, key: MessageKey): string {
  return dictionaries[lang][key] ?? en[key];
}

/** The app language, kept on this device, and a translator for it. */
export function useLanguage(): { lang: AppLanguage; setLang: (l: AppLanguage) => void; t: (key: MessageKey) => string } {
  const [lang, setLang] = usePref<AppLanguage>("app_language", deviceLanguage());
  return { lang, setLang, t: (key) => translate(lang, key) };
}

/** Languages a viewer can pick for For You videos (server setting). */
export const VIDEO_LANGUAGES = [
  { code: "am", name: "አማርኛ", english: "Amharic" },
  { code: "en", name: "English", english: "English" },
  { code: "om", name: "Afaan Oromoo", english: "Afaan Oromo" },
  { code: "ti", name: "ትግርኛ", english: "Tigrinya" },
  { code: "so", name: "Soomaali", english: "Somali" },
] as const;
