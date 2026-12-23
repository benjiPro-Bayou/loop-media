import { useState } from "react";
import { ActivityIndicator, ScrollView, View } from "react-native";
import { setCreation, useCreation } from "../lib/creation";
import { useLoad, useSoundSearch, useTrends, type Sound } from "../lib/discover";
import { useApi } from "../lib/api";
import { unwrap } from "@loop/api-client";
import { usePref } from "../lib/prefs";
import { color } from "../lib/theme";
import { Empty, IconButton, SearchField, Sheet, Tabs } from "./kit";
import { SoundRow, useSoundPreview } from "./SoundRow";
import { Button } from "./ui";

// Screen 11 Sounds (ADR 0041). Every published video with audio gives its
// creator an original sound; For you and Trending rank them by videos made
// with them this week, search matches titles ("original sound - @handle").
// Saved sound IDs stay on the phone (at most 40, the secure store keeps
// small values only). "Original" keeps the clip's own audio.
const TABS = ["For you", "Trending", "Saved", "Original"] as const;

export function SoundsSheet({ visible, onClose }: { visible: boolean; onClose: () => void }) {
  const [tab, setTab] = useState<(typeof TABS)[number]>("For you");
  const [q, setQ] = useState("");
  const current = useCreation().sound;
  const [picked, setPicked] = useState<Sound | null>(null);
  const [playing, setPlaying] = useState<string | null>(null);
  const [savedIds, setSavedIds] = usePref<string[]>("sounds.saved.v2", []);
  const { api } = useApi();
  const saved = useLoad(
    visible && tab === "Saved" && savedIds.length
      ? () =>
          Promise.all(savedIds.map((id) => api.GET("/sounds/{sound_id}", { params: { path: { sound_id: id } } }).then(unwrap).catch(() => null))).then((xs) =>
            xs.filter((x): x is Sound => !!x),
          )
      : null,
    [] as Sound[],
    [api, visible, tab, savedIds.join(",")],
  ).data;
  const trends = useTrends();
  const found = useSoundSearch(visible ? q : "");
  const preview = [...trends.data.sounds, ...found.data, ...saved].find((s) => s.id === playing);
  useSoundPreview(visible ? preview?.audio_url : undefined, !!preview);

  const list = q.trim() ? found.data : tab === "Saved" ? saved : tab === "Trending" ? [...trends.data.sounds].sort((a, b) => b.video_count - a.video_count) : trends.data.sounds;
  const loading = q.trim() ? found.loading : tab !== "Saved" && trends.loading;
  const close = () => {
    setPlaying(null);
    onClose();
  };
  return (
    <Sheet visible={visible} onClose={close} title="Sounds" height="80%">
      <View style={{ paddingHorizontal: 14, gap: 4 }}>
        <SearchField value={q} onChange={setQ} placeholder="Search sounds" style={{ flex: 0 }} />
      </View>
      {!q.trim() ? <Tabs tabs={TABS} value={tab} onChange={setTab} /> : null}
      <ScrollView contentContainerStyle={{ padding: 14, gap: 4 }}>
        {!q.trim() && tab === "Original" ? (
          <Empty icon="mic" title="Use your clip’s own sound" detail="Your video keeps the sound you recorded.">
            <Button label="Use original sound" variant="secondary" onPress={() => { setCreation({ sound: null }); close(); }} />
          </Empty>
        ) : loading && list.length === 0 ? (
          <ActivityIndicator accessibilityLabel="Loading" color={color.muted} style={{ marginTop: 24 }} />
        ) : list.length === 0 ? (
          <Empty
            icon="library-music"
            title={q.trim() ? `No sounds match “${q.trim()}”` : tab === "Saved" ? "No saved sounds" : "No sounds yet"}
            detail={q.trim() ? "Try a creator’s @handle." : tab === "Saved" ? "Tap the bookmark on a sound to keep it here." : "Sounds appear once videos with audio are published."}
          />
        ) : (
          list.map((s) => {
            const isSaved = savedIds.includes(s.id);
            return (
              <SoundRow
                key={s.id}
                sound={s}
                playing={playing === s.id}
                onTogglePlay={() => setPlaying(playing === s.id ? null : s.id)}
                selected={picked?.id === s.id || (!picked && current?.id === s.id)}
                onPress={() => setPicked(picked?.id === s.id ? null : s)}
                right={
                  <IconButton
                    icon={isSaved ? "bookmark" : "bookmark-border"}
                    label={isSaved ? "Remove from saved" : "Save sound"}
                    size={20}
                    tint={isSaved ? color.accent : color.muted}
                    onPress={() => setSavedIds(isSaved ? savedIds.filter((x) => x !== s.id) : [s.id, ...savedIds].slice(0, 40))}
                  />
                }
              />
            );
          })
        )}
      </ScrollView>
      {picked ? (
        <View style={{ paddingHorizontal: 14, paddingTop: 8 }}>
          <Button label="Use this sound" onPress={() => { setCreation({ sound: { id: picked.id, t: picked.title, a: "" } }); setPicked(null); close(); }} />
        </View>
      ) : null}
    </Sheet>
  );
}
