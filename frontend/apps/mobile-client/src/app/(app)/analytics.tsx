import { useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { Empty, Header, IconButton, Page, Tabs, Tile } from "../../components/kit";
import { Icon, Notice, Screen } from "../../components/ui";
import { change, useCreatorAnalytics, type CreatorAnalytics } from "../../lib/analytics";
import { useApi } from "../../lib/api";
import { useLiveStreamsMine } from "../../lib/live";
import { color, font, radius } from "../../lib/theme";
import { compact, useCreatorVideos, useProfile } from "../../lib/videos";

// Screen 21 Creator analytics (ADR 0021): views, profile views, likes and
// new followers against the period before, daily views, top posts; Content
// lists the most viewed videos with average watch time; Followers shows new
// followers per day; LIVE lists the creator's streams. Audience age and
// location are not collected (consent is an open question).
const TABS = ["Overview", "Content", "Followers", "LIVE"] as const;
const RANGES = [
  { days: 7, label: "Last 7 days" },
  { days: 28, label: "Last 28 days" },
  { days: 60, label: "Last 60 days" },
] as const;

export default function Analytics() {
  const { me } = useApi();
  const [tab, setTab] = useState<(typeof TABS)[number]>("Overview");
  const [range, setRange] = useState(0);
  const { data, error } = useCreatorAnalytics(RANGES[range]!.days);
  const [about, setAbout] = useState(false);
  return (
    <Screen>
      <Header title="Analytics" right={<IconButton icon="info-outline" label="About analytics" onPress={() => setAbout((a) => !a)} />} />
      <Tabs tabs={TABS} value={tab} onChange={setTab} />
      <Page>
        {about ? (
          <Notice
            tone="ok"
            title="About these figures"
            detail="Days are in UTC. A view counts once per person per video every 30 minutes; your own views, likes and comments are not counted. Changes compare with the period just before."
          />
        ) : null}
        {tab !== "LIVE" ? (
          <Pressable style={styles.range} onPress={() => setRange((r) => (r + 1) % RANGES.length)} accessibilityRole="button" accessibilityLabel={`Date range: ${RANGES[range]!.label}`}>
            <Text style={styles.rangeText}>{RANGES[range]!.label}</Text>
            <Icon name="expand-more" size={18} />
          </Pressable>
        ) : null}
        {error ? <Notice title="Couldn’t load analytics" detail={error} /> : null}
        {tab === "LIVE" ? <LiveTab /> : !data ? null : tab === "Overview" ? <OverviewTab data={data} creatorId={me?.id} /> : tab === "Content" ? <ContentTab data={data} creatorId={me?.id} /> : <FollowersTab data={data} creatorId={me?.id} />}
      </Page>
    </Screen>
  );
}

function Kpi({ name, value, previous, signed }: { name: string; value: number; previous: number; signed?: boolean }) {
  const c = change(value, previous);
  return (
    <View style={styles.kpi} accessible accessibilityLabel={`${name}: ${value}${c ? `, ${c.text} on the period before` : ""}`}>
      <Text style={styles.kpiN}>{name}</Text>
      <Text style={styles.kpiV}>{(signed && value > 0 ? "+" : "") + compact(value)}</Text>
      {c ? <Text style={[styles.kpiD, { color: c.up ? color.accent : color.live }]}>{c.text}</Text> : <Text style={styles.kpiD}> </Text>}
    </View>
  );
}

function Bars({ title, values, dates }: { title: string; values: number[]; dates: string[] }) {
  const max = Math.max(1, ...values);
  const total = values.reduce((a, b) => a + b, 0);
  const short = (d: string) => new Date(`${d}T00:00:00Z`).toLocaleDateString("en-US", { month: "short", day: "numeric", timeZone: "UTC" });
  const peak = values.indexOf(Math.max(...values));
  return (
    <View style={styles.card}>
      <Text style={styles.cardTitle}>{title}</Text>
      <View style={styles.bars} accessibilityRole="image" accessibilityLabel={`${title}: ${total} in total, most on ${short(dates[peak] ?? dates[0] ?? "")}`}>
        {values.map((v, i) => (
          <View key={dates[i]} style={styles.barCol}>
            <View style={[styles.bar, { height: `${Math.max(2, (100 * v) / max)}%`, backgroundColor: v > 0 && i === peak ? color.accent : color.line2 }]} />
          </View>
        ))}
      </View>
      <View style={styles.axis}>
        <Text style={styles.day}>{dates[0] ? short(dates[0]) : ""}</Text>
        <Text style={styles.day}>{dates.length ? short(dates[dates.length - 1]!) : ""}</Text>
      </View>
    </View>
  );
}

function OverviewTab({ data, creatorId }: { data: CreatorAnalytics; creatorId?: string }) {
  const { videos } = useCreatorVideos(creatorId);
  const cover = (id: string) => videos.find((v) => v.id === id)?.playback?.thumbnail_url;
  return (
    <>
      <View style={styles.kpis}>
        <Kpi name="Video views" value={data.video_views.value} previous={data.video_views.previous} />
        <Kpi name="Profile views" value={data.profile_views.value} previous={data.profile_views.previous} />
        <Kpi name="Likes" value={data.likes.value} previous={data.likes.previous} />
        <Kpi name="New followers" value={data.new_followers.value} previous={data.new_followers.previous} signed />
      </View>
      <Bars title="Video views" values={data.daily.map((d) => d.views)} dates={data.daily.map((d) => d.date)} />
      <Text style={styles.cardTitle}>Top posts</Text>
      {data.top_videos.length === 0 ? (
        <Text style={styles.muted}>No views in this period yet.</Text>
      ) : (
        <View style={{ flexDirection: "row", gap: 6 }}>
          {data.top_videos.slice(0, 3).map((t) => (
            <Tile key={t.video_id} style={styles.post} label={compact(t.views)} cover={cover(t.video_id)} />
          ))}
          {Array.from({ length: Math.max(0, 3 - data.top_videos.length) }, (_, i) => (
            <View key={i} style={styles.post} />
          ))}
        </View>
      )}
    </>
  );
}

function ContentTab({ data, creatorId }: { data: CreatorAnalytics; creatorId?: string }) {
  const { videos } = useCreatorVideos(creatorId);
  const secs = (ms: number) => `${(ms / 1000).toFixed(1)}s`;
  return (
    <>
      <View style={styles.kpis}>
        <Kpi name="Comments" value={data.comments.value} previous={data.comments.previous} />
        <View style={styles.kpi}>
          <Text style={styles.kpiN}>Average watch time</Text>
          <Text style={styles.kpiV}>{secs(data.avg_watch_ms)}</Text>
          <Text style={styles.kpiD}> </Text>
        </View>
      </View>
      <Text style={styles.cardTitle}>Most viewed</Text>
      {data.top_videos.length === 0 ? <Empty icon="insights" title="No views yet" detail="Views of your videos in this period show up here." /> : null}
      {data.top_videos.map((t, i) => {
        const v = videos.find((x) => x.id === t.video_id);
        return (
          <View key={t.video_id} style={styles.row}>
            <Text style={styles.rank}>{i + 1}</Text>
            <Tile style={styles.thumb} cover={v?.playback?.thumbnail_url} a11y="Video cover" />
            <View style={{ flex: 1 }}>
              <Text style={styles.rowTitle} numberOfLines={2}>
                {v?.caption || "Untitled video"}
              </Text>
              <Text style={styles.muted}>
                {compact(t.views)} views · {secs(t.avg_watch_ms)} avg watch
              </Text>
            </View>
          </View>
        );
      })}
      {data.sources.length ? (
        <View style={styles.card}>
          <Text style={styles.cardTitle}>Where views came from</Text>
          {data.sources.map((s) => (
            <View key={s.source} style={styles.srcRow}>
              <Text style={styles.srcName}>{SOURCE[s.source]}</Text>
              <Text style={styles.srcVal}>{Math.round((100 * s.views) / Math.max(1, data.video_views.value))}%</Text>
            </View>
          ))}
        </View>
      ) : null}
    </>
  );
}

const SOURCE: Record<string, string> = { feed: "For You feed", profile: "Your profile", search: "Search", link: "Shared links", other: "Other" };

function FollowersTab({ data, creatorId }: { data: CreatorAnalytics; creatorId?: string }) {
  const { followers } = useProfile(creatorId);
  return (
    <>
      <View style={styles.kpis}>
        <View style={styles.kpi}>
          <Text style={styles.kpiN}>Followers</Text>
          <Text style={styles.kpiV}>{compact(followers)}</Text>
          <Text style={styles.kpiD}> </Text>
        </View>
        <Kpi name="New followers" value={data.new_followers.value} previous={data.new_followers.previous} signed />
      </View>
      <Bars title="New followers" values={data.daily.map((d) => d.follows)} dates={data.daily.map((d) => d.date)} />
    </>
  );
}

function LiveTab() {
  const { items, loading } = useLiveStreamsMine();
  if (!loading && items.length === 0) return <Empty icon="sensors" title="No LIVE streams yet" detail="Your LIVE streams, with peak viewers, show up here." />;
  return (
    <>
      {items.map((s) => {
        const mins = s.started_at && s.ended_at ? Math.round((new Date(s.ended_at).getTime() - new Date(s.started_at).getTime()) / 60000) : null;
        return (
          <View key={s.id} style={styles.row}>
            <Icon name="sensors" size={22} tint={s.status === "live" ? color.live : color.muted} />
            <View style={{ flex: 1 }}>
              <Text style={styles.rowTitle} numberOfLines={1}>
                {s.title}
              </Text>
              <Text style={styles.muted}>
                {new Date(s.created_at).toLocaleDateString()} · {s.status === "live" ? "LIVE now" : s.status === "stopped" ? "Ended by a moderator" : s.started_at ? `${mins ?? 0} min` : "Never started"} · peak {compact(s.peak_viewers)}
              </Text>
            </View>
          </View>
        );
      })}
    </>
  );
}

const styles = StyleSheet.create({
  range: { flexDirection: "row", alignItems: "center", gap: 4, alignSelf: "flex-start", backgroundColor: color.surface3, borderRadius: radius.sm, paddingHorizontal: 12, minHeight: 36 },
  rangeText: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  kpis: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  kpi: { width: "48.5%", flexGrow: 1, backgroundColor: color.surface, borderRadius: radius.md, padding: 12, gap: 2 },
  kpiN: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  kpiV: { fontFamily: font.display, fontSize: 22, color: color.text },
  kpiD: { fontFamily: font.uiBold, fontSize: 11, color: color.muted },
  card: { backgroundColor: color.surface, borderRadius: radius.md, padding: 14, gap: 12 },
  cardTitle: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  bars: { flexDirection: "row", height: 120, gap: 3, alignItems: "flex-end" },
  barCol: { flex: 1, height: "100%", justifyContent: "flex-end" },
  bar: { width: "100%", borderRadius: 3 },
  axis: { flexDirection: "row", justifyContent: "space-between" },
  day: { fontFamily: font.ui, fontSize: 10, color: color.muted },
  post: { flex: 1, aspectRatio: 0.85, borderRadius: radius.sm },
  muted: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  row: { flexDirection: "row", alignItems: "center", gap: 10, paddingVertical: 6 },
  rank: { fontFamily: font.uiBold, fontSize: 13, color: color.muted, width: 18, textAlign: "center" },
  thumb: { width: 44, height: 58, borderRadius: 6 },
  rowTitle: { fontFamily: font.uiMedium, fontSize: 13, color: color.text },
  srcRow: { flexDirection: "row", justifyContent: "space-between" },
  srcName: { fontFamily: font.ui, fontSize: 13, color: color.text2 },
  srcVal: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
});
