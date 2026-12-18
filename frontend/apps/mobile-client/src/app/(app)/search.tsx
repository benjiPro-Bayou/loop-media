import { router, useLocalSearchParams } from "expo-router";
import { unwrap, type Schemas, type Video } from "@loop/api-client";
import { useEffect, useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Empty, IconButton, PreviewTag, SearchField, SmallButton, Tabs, Tile, goBack } from "../../components/kit";
import { Avatar, Icon, Screen } from "../../components/ui";
import { useApi } from "../../lib/api";
import { useEngagement } from "../../lib/engagement";
import { useLiveSearch, useSoundSearch } from "../../lib/discover";
import { SoundRow, useSoundPreview } from "../../components/SoundRow";
import { creator, preview, results, sounds } from "../../lib/preview";
import { color, font } from "../../lib/theme";
import { compact, useProfile } from "../../lib/videos";

// Screen 08 Search results: Top, Videos, Users, Sounds and LIVE (Shop is
// out of the first release). Users and videos come from /search (OpenSearch,
// ADR 0014); sounds and LIVE streams from /search/sounds and /search/live
// (ADR 0041). Preview test builds show the design's sample results instead.
const TABS = ["Top", "Videos", "Users", "Sounds", "LIVE"] as const;

export default function Search() {
  const insets = useSafeAreaInsets();
  const params = useLocalSearchParams<{ q?: string }>();
  const [q, setQ] = useState(params.q ?? "");
  const [submitted, setSubmitted] = useState(params.q ?? "");
  const [tab, setTab] = useState<(typeof TABS)[number]>("Top");
  const eng = useEngagement();
  const following = eng.has("follow", creator.handle);
  const showUsers = tab === "Top" || tab === "Users";
  const showVideos = tab === "Top" || tab === "Videos";
  return (
    <Screen style={{ paddingTop: insets.top }}>
      <View style={styles.top}>
        <IconButton icon="arrow-back-ios-new" label="Back" size={22} onPress={() => goBack("/discover")} />
        <SearchField value={q} onChange={setQ} placeholder="Search" onSubmit={() => setSubmitted(q.trim())} autoFocus={!params.q} />
        <Pressable onPress={() => setSubmitted(q.trim())} accessibilityRole="button" style={styles.goBtn}>
          <Text style={styles.go}>Search</Text>
        </Pressable>
      </View>
      {submitted ? <Tabs tabs={TABS} value={tab} onChange={setTab} scroll /> : null}
      {!submitted ? (
        <Empty icon="search" title="Search Loop" detail="Find videos, creators, sounds and hashtags." />
      ) : !preview ? (
        <LiveResults q={submitted} tab={tab} />
      ) : (
        <ScrollView contentContainerStyle={{ padding: 12, gap: 12 }}>
          <PreviewTag />
          {showUsers ? (
            <View style={styles.user}>
              <Pressable style={[styles.user, { flex: 1 }]} onPress={() => router.push({ pathname: "/u/[id]", params: { id: creator.handle } })} accessibilityRole="button">
                <Avatar name={creator.name} size={48} />
                <View style={{ flex: 1 }}>
                  <Text style={styles.handle}>{creator.handle}</Text>
                  <Text style={styles.meta}>{creator.name} · 1.2M followers</Text>
                </View>
              </Pressable>
              <SmallButton label={following ? "Following" : "Follow"} tone={following ? "surface" : "accent"} onPress={() => void eng.toggle("follow", creator.handle)} />
            </View>
          ) : null}
          {tab === "Sounds"
            ? sounds.map((s) => (
                <View key={s.t} style={styles.user}>
                  <View style={styles.soundIcon}>
                    <Icon name="music-note" />
                  </View>
                  <View style={{ flex: 1 }}>
                    <Text style={styles.handle}>{s.t}</Text>
                    <Text style={styles.meta}>
                      {s.a} · {s.uses}
                    </Text>
                  </View>
                </View>
              ))
            : null}
          {tab === "LIVE" ? <Empty icon="sensors" title="No one is LIVE for this search" /> : null}
          {showVideos ? (
            <View style={styles.grid}>
              {results.map((r) => (
                <View key={r.t} style={styles.cell}>
                  <Tile label={r.v} style={styles.tile} onPress={() => router.replace("/feed")} />
                  <Text style={styles.title} numberOfLines={2}>
                    {r.t}
                  </Text>
                  <View style={styles.by}>
                    <Avatar name={r.u} size={18} />
                    <Text style={[styles.meta, { flex: 1 }]} numberOfLines={1}>
                      {r.u}
                    </Text>
                    <Icon name="favorite-border" size={14} tint={color.muted} />
                    <Text style={styles.meta}>{r.l}</Text>
                  </View>
                </View>
              ))}
            </View>
          ) : null}
        </ScrollView>
      )}
    </Screen>
  );
}

function useSearch<T>(path: "/search/users" | "/search/videos", q: string, enabled: boolean): { items: T[]; loading: boolean; failed: boolean } {
  const { api } = useApi();
  const [state, setState] = useState<{ items: T[]; loading: boolean; failed: boolean }>({ items: [], loading: false, failed: false });
  useEffect(() => {
    if (!enabled || !q) return;
    let live = true;
    setState({ items: [], loading: true, failed: false });
    api
      .GET(path, { params: { query: { q, limit: 30 } } })
      .then((r) => live && setState({ items: unwrap(r).items as T[], loading: false, failed: false }))
      .catch(() => live && setState({ items: [], loading: false, failed: true }));
    return () => {
      live = false;
    };
  }, [api, path, q, enabled]);
  return state;
}

function LiveResults({ q, tab }: { q: string; tab: (typeof TABS)[number] }) {
  const showUsers = tab === "Top" || tab === "Users";
  const showVideos = tab === "Top" || tab === "Videos";
  const people = useSearch<Schemas["User"]>("/search/users", q, showUsers);
  const videos = useSearch<Video>("/search/videos", q, showVideos);
  if (tab === "Sounds") return <SoundResults q={q} />;
  if (tab === "LIVE") return <LiveStreamResults q={q} />;
  const users = showUsers ? (tab === "Top" ? people.items.slice(0, 3) : people.items) : [];
  const vids = showVideos ? videos.items : [];
  if ((showUsers && people.loading) || (showVideos && videos.loading)) return null;
  if (!users.length && !vids.length) {
    const failed = (showUsers && people.failed) || (showVideos && videos.failed);
    return <Empty icon="search-off" title={failed ? "Search didn’t work" : `No results for “${q}”`} detail={failed ? "Check your connection and try again." : "Try another word or a #hashtag."} />;
  }
  return (
    <ScrollView contentContainerStyle={{ padding: 12, gap: 12 }}>
      {users.map((u) => (
        <UserResult key={u.id} u={u} />
      ))}
      {vids.length ? (
        <View style={styles.grid}>
          {vids.map((v) => (
            <VideoResult key={v.id} v={v} />
          ))}
        </View>
      ) : null}
    </ScrollView>
  );
}

function SoundResults({ q }: { q: string }) {
  const found = useSoundSearch(q);
  const [playing, setPlaying] = useState<string | null>(null);
  useSoundPreview(found.data.find((s) => s.id === playing)?.audio_url, !!playing);
  if (found.loading && !found.data.length) return null;
  if (!found.data.length)
    return <Empty icon="music-off" title={found.failed ? "Search didn’t work" : `No sounds for “${q}”`} detail={found.failed ? "Check your connection and try again." : "Sounds are named after their creator, like “original sound - @handle”."} />;
  return (
    <ScrollView contentContainerStyle={{ padding: 12, gap: 4 }}>
      {found.data.map((s) => (
        <SoundRow
          key={s.id}
          sound={s}
          playing={playing === s.id}
          onTogglePlay={() => setPlaying(playing === s.id ? null : s.id)}
          onPress={() => {
            setPlaying(null);
            router.push({ pathname: "/sound/[id]", params: { id: s.id } });
          }}
        />
      ))}
    </ScrollView>
  );
}

function LiveStreamResults({ q }: { q: string }) {
  const found = useLiveSearch(q);
  if (found.loading && !found.data.length) return null;
  if (!found.data.length) return <Empty icon="sensors" title={found.failed ? "Search didn’t work" : "No one is LIVE for this search"} detail={found.failed ? "Check your connection and try again." : undefined} />;
  return (
    <ScrollView contentContainerStyle={{ padding: 12, gap: 12 }}>
      {found.data.map((s) => (
        <LiveResult key={s.id} s={s} />
      ))}
    </ScrollView>
  );
}

function LiveResult({ s }: { s: Schemas["LiveStream"] }) {
  const { profile } = useProfile(s.creator_id, { fresh: false });
  const name = profile?.handle ? `@${profile.handle}` : "";
  return (
    <Pressable style={styles.user} onPress={() => router.push({ pathname: "/live/[id]", params: { id: s.id } })} accessibilityRole="button" accessibilityLabel={`${s.title}, LIVE, ${name}`}>
      <View style={[styles.soundIcon, { backgroundColor: color.live }]}>
        <Icon name="sensors" tint={color.onAccent} />
      </View>
      <View style={{ flex: 1 }}>
        <Text style={styles.handle} numberOfLines={1}>
          {s.title}
        </Text>
        <Text style={styles.meta}>
          {name}
          {s.topic ? ` · ${s.topic}` : ""} · {compact(s.viewers)} watching
        </Text>
      </View>
    </Pressable>
  );
}

function UserResult({ u }: { u: Schemas["User"] }) {
  const eng = useEngagement();
  const { me } = useApi();
  const { profile, followers } = useProfile(u.id, { fresh: false });
  const following = eng.has("follow", u.id);
  return (
    <View style={styles.user}>
      <Pressable style={[styles.user, { flex: 1 }]} onPress={() => router.push({ pathname: "/u/[id]", params: { id: u.id } })} accessibilityRole="button">
        <Avatar name={u.display_name} size={48} />
        <View style={{ flex: 1 }}>
          <Text style={styles.handle}>@{u.handle}</Text>
          <Text style={styles.meta}>
            {u.display_name}
            {profile ? ` · ${compact(followers)} followers` : ""}
          </Text>
        </View>
      </Pressable>
      {me?.id !== u.id ? (
        <SmallButton label={following ? "Following" : "Follow"} tone={following ? "surface" : "accent"} onPress={() => void eng.toggle("follow", u.id)} />
      ) : null}
    </View>
  );
}

function VideoResult({ v }: { v: Video }) {
  const { profile } = useProfile(v.creator_id, { fresh: false });
  const name = profile?.display_name ?? "";
  return (
    <View style={styles.cell}>
      <Tile style={styles.tile} cover={v.playback?.thumbnail_url} a11y={v.caption || "Video"} onPress={() => router.replace("/feed")} />
      <Text style={styles.title} numberOfLines={2}>
        {v.caption}
      </Text>
      <View style={styles.by}>
        <Avatar name={name || "?"} size={18} />
        <Text style={[styles.meta, { flex: 1 }]} numberOfLines={1}>
          {name}
        </Text>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  top: { flexDirection: "row", alignItems: "center", gap: 8, paddingHorizontal: 6, paddingVertical: 6 },
  goBtn: { minHeight: 44, minWidth: 52, paddingHorizontal: 6, alignItems: "center", justifyContent: "center" },
  go: { fontFamily: font.uiBold, fontSize: 14, color: color.accent },
  user: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 56 },
  handle: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  meta: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  soundIcon: { width: 48, height: 48, borderRadius: 8, backgroundColor: color.surface3, alignItems: "center", justifyContent: "center" },
  grid: { flexDirection: "row", flexWrap: "wrap", gap: 10 },
  cell: { width: "48.5%", gap: 6 },
  tile: { aspectRatio: 0.75, borderRadius: 8 },
  title: { fontFamily: font.uiMedium, fontSize: 13, color: color.text },
  by: { flexDirection: "row", alignItems: "center", gap: 6 },
});
