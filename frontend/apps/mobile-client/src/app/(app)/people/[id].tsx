import { useLocalSearchParams } from "expo-router";
import { unwrap } from "@loop/api-client";
import { useState } from "react";
import { View } from "react-native";
import { FollowButton } from "../../../components/FollowButton";
import { Header, SmallButton, Tabs } from "../../../components/kit";
import { PeopleList } from "../../../components/PeopleList";
import { Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { usePeople, useProfile } from "../../../lib/videos";

// Who a user follows and who follows them (ADR 0062), opened from the
// counts on a profile. Private accounts show theirs to followers only.
const TABS = ["Following", "Followers"] as const;

export default function People() {
  const { id, list } = useLocalSearchParams<{ id: string; list?: string }>();
  const [tab, setTab] = useState<(typeof TABS)[number]>(list === "followers" ? "Followers" : "Following");
  const { api, me } = useApi();
  // Followers removed here (ADR 0063) leave the list at once.
  const [removed, setRemoved] = useState<string[]>([]);
  function remove(userId: string) {
    setRemoved((r) => [...r, userId]);
    api
      .DELETE("/users/me/followers/{user_id}", { params: { path: { user_id: userId } } })
      .then(unwrap)
      .catch(() => setRemoved((r) => r.filter((x) => x !== userId)));
  }
  const { profile } = useProfile(id, { fresh: false });
  const people = usePeople(tab === "Followers" ? "followers" : "following", id);
  const own = id === me?.id;
  const hidden = !own && profile?.private_account && !profile.viewer_follows;
  return (
    <Screen>
      <Header title={profile ? `@${profile.handle}` : ""} />
      <Tabs tabs={TABS} value={tab} onChange={setTab} stretch />
      <PeopleList
        list={own && tab === "Followers" ? { ...people, items: people.items.filter((u) => !removed.includes(u.id)) } : people}
        icon="group"
        empty={hidden ? "This account is private" : tab === "Followers" ? "No followers yet" : "Not following anyone yet"}
        detail={hidden ? "Follow it to see who it follows." : undefined}
        action={(u) =>
          u.id === me?.id ? null : (
            <View style={{ flexDirection: "row", gap: 8 }}>
              <FollowButton id={u.id} />
              {own && tab === "Followers" ? <SmallButton label="Remove" a11yLabel={`Remove follower @${u.handle}`} onPress={() => remove(u.id)} /> : null}
            </View>
          )
        }
      />
    </Screen>
  );
}
