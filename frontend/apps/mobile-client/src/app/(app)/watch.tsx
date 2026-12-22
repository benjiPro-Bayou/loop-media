import type { Video } from "@loop/api-client";
import { useLocalSearchParams } from "expo-router";
import { useRef, useState } from "react";
import { FlatList, type ListViewToken, StyleSheet, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { CommentsSheet } from "../../components/CommentsSheet";
import { Slide } from "../../components/FeedSlide";
import { Empty, IconButton, goBack } from "../../components/kit";
import { Screen } from "../../components/ui";
import { OptionsSheet, ReportSheet, ShareSheet, type VideoRef } from "../../components/VideoSheets";
import { useWatchTime } from "../../lib/analytics";
import { useWatchList } from "../../lib/discover";
import { creatorLabel } from "../../lib/format";

// Watch: full-screen paging through one list (a sound's, a hashtag's, a
// playlist's or a profile's videos), opened at the video that was tapped;
// ?comments=1 opens its comments too (activity about a comment).
export default function Watch() {
  const insets = useSafeAreaInsets();
  const { videos, start } = useWatchList();
  const [height, setHeight] = useState(0);
  const [activeId, setActiveId] = useState<string | null>(videos[start]?.id ?? null);
  const { comments } = useLocalSearchParams<{ comments?: string }>();
  const [commentsFor, setCommentsFor] = useState<Video | null>(comments ? (videos[start] ?? null) : null);
  const [shareFor, setShareFor] = useState<VideoRef | null>(null);
  const [optionsFor, setOptionsFor] = useState<VideoRef | null>(null);
  const [reportFor, setReportFor] = useState<VideoRef | null>(null);
  useWatchTime(activeId, "profile");
  const onViewable = useRef(({ viewableItems }: { viewableItems: ListViewToken[] }) => {
    setActiveId((viewableItems[0]?.item as Video | undefined)?.id ?? null);
  }).current;
  const ref = (v: Video): VideoRef => ({ id: v.id, creator: creatorLabel(v.creator_id), creatorId: v.creator_id, caption: v.caption });
  return (
    <Screen>
      <View style={{ flex: 1 }} onLayout={(e) => setHeight(e.nativeEvent.layout.height)}>
        {videos.length === 0 ? (
          <Empty icon="video-library" title="Nothing to play" />
        ) : height > 0 ? (
          <FlatList
            data={videos}
            keyExtractor={(v) => v.id}
            pagingEnabled
            snapToInterval={height}
            decelerationRate="fast"
            showsVerticalScrollIndicator={false}
            initialScrollIndex={Math.min(start, videos.length - 1)}
            getItemLayout={(_, index) => ({ length: height, offset: height * index, index })}
            viewabilityConfig={{ itemVisiblePercentThreshold: 60 }}
            onViewableItemsChanged={onViewable}
            windowSize={3}
            renderItem={({ item }) => (
              <Slide
                video={item}
                height={height}
                active={item.id === activeId}
                onComments={() => setCommentsFor(item)}
                onShare={() => setShareFor(ref(item))}
                onLongPress={() => setOptionsFor(ref(item))}
              />
            )}
          />
        ) : null}
        <View style={[styles.back, { top: insets.top + 6 }]}>
          <IconButton icon="arrow-back-ios-new" label="Back" onPress={() => goBack("/discover")} />
        </View>
      </View>
      <CommentsSheet video={commentsFor} onClose={() => setCommentsFor(null)} />
      <ShareSheet video={shareFor} onClose={() => setShareFor(null)} onReport={() => { setReportFor(shareFor); setShareFor(null); }} />
      <OptionsSheet video={optionsFor} onClose={() => setOptionsFor(null)} onReport={() => { setReportFor(optionsFor); setOptionsFor(null); }} />
      <ReportSheet video={reportFor} onClose={() => setReportFor(null)} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  back: { position: "absolute", left: 8 },
});
