import { useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Header, SmallButton, Tabs } from "../../../components/kit";
import { PeopleList } from "../../../components/PeopleList";
import { Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { useEngagement } from "../../../lib/engagement";
import { usePeople, useProfile } from "../../../lib/videos";

// Who a user follows and who follows them (ADR 0062), opened from the
// counts on a profile. Private accounts show theirs to followers only.
const TABS = ["Following", "Followers"] as const;

export default function People() {
  const { id, list } = useLocalSearchParams<{ id: string; list?: string }>();
  const [tab, setTab] = useState<(typeof TABS)[number]>(list === "followers" ? "Followers" : "Following");
  const { me } = useApi();
  const { profile } = useProfile(id, { fresh: false });
  const people = usePeople(tab === "Followers" ? "followers" : "following", id);
  const own = id === me?.id;
  const hidden = !own && profile?.private_account && !profile.viewer_follows;
  return (
    <Screen>
      <Header title={profile ? `@${profile.handle}` : ""} />
      <Tabs tabs={TABS} value={tab} onChange={setTab} stretch />
      <PeopleList
        list={people}
        icon="group"
        empty={hidden ? "This account is private" : tab === "Followers" ? "No followers yet" : "Not following anyone yet"}
        detail={hidden ? "Follow it to see who it follows." : undefined}
        action={(u) => (u.id === me?.id ? null : <FollowButton id={u.id} />)}
      />
    </Screen>
  );
}

function FollowButton({ id }: { id: string }) {
  const eng = useEngagement();
  // Reading the profile once tells the app whether you follow them.
  useProfile(id, { fresh: false });
  const on = eng.has("follow", id);
  return <SmallButton label={on ? "Following" : "Follow"} tone={on ? "surface" : "accent"} onPress={() => void eng.toggle("follow", id)} />;
}
