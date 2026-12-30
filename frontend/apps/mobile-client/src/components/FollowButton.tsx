import type { StyleProp, ViewStyle } from "react-native";
import { useEngagement } from "../lib/engagement";
import { useProfile } from "../lib/videos";
import { SmallButton } from "./kit";

/** Follow, Requested (a private account has not answered) or Following. */
export function FollowButton({ id, follow = "Follow", following = "Following", style }: { id: string; follow?: string; following?: string; style?: StyleProp<ViewStyle> }) {
  const eng = useEngagement();
  // Reading the profile once tells the app whether you follow them.
  useProfile(id, { fresh: false });
  const state = eng.followState(id);
  return (
    <SmallButton
      label={state === "following" ? following : state === "requested" ? "Requested" : follow}
      a11yLabel={state === "requested" ? "Requested. Tap to withdraw your request" : undefined}
      tone={state === "none" ? "accent" : "surface"}
      onPress={() => void eng.toggle("follow", id)}
      style={style}
    />
  );
}
