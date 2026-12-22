import { unwrap } from "@loop/api-client";
import { useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { FollowButton } from "../../components/FollowButton";
import { Header, SmallButton } from "../../components/kit";
import { PeopleList } from "../../components/PeopleList";
import { Screen } from "../../components/ui";
import { useApi } from "../../lib/api";
import { color, font } from "../../lib/theme";
import { usePeople } from "../../lib/videos";

// People asking to follow your private account (ADR 0063), opened from a
// request in Activity or from Privacy. Someone let in stays on the list
// with Follow back; someone declined leaves it and is not told.
export default function FollowRequests() {
  const { api } = useApi();
  const people = usePeople("requests");
  const [answers, setAnswers] = useState<Record<string, "accepted" | "declined">>({});
  const [error, setError] = useState(false);
  async function answer(id: string, accept: boolean) {
    setError(false);
    setAnswers((a) => ({ ...a, [id]: accept ? "accepted" : "declined" }));
    const path = { params: { path: { user_id: id } } };
    try {
      unwrap(accept ? await api.PUT("/users/me/follow-requests/{user_id}", path) : await api.DELETE("/users/me/follow-requests/{user_id}", path));
    } catch {
      setError(true);
      setAnswers(({ [id]: _, ...rest }) => rest);
    }
  }
  return (
    <Screen>
      <Header title="Follow requests" />
      {error ? (
        <Text style={styles.error} accessibilityRole="alert">
          That didn’t work. They may have withdrawn their request.
        </Text>
      ) : null}
      <PeopleList
        list={{ ...people, items: people.items.filter((u) => answers[u.id] !== "declined") }}
        icon="person-add"
        empty="No follow requests"
        detail="When your account is private, people who want to follow you show up here."
        action={(u) =>
          answers[u.id] === "accepted" ? (
            <FollowButton id={u.id} follow="Follow back" following="Friends" />
          ) : (
            <View style={{ flexDirection: "row", gap: 8 }}>
              <SmallButton label="Accept" a11yLabel={`Accept @${u.handle}`} tone="accent" onPress={() => void answer(u.id, true)} />
              <SmallButton label="Decline" a11yLabel={`Decline @${u.handle}`} onPress={() => void answer(u.id, false)} />
            </View>
          )
        }
      />
    </Screen>
  );
}

const styles = StyleSheet.create({
  error: { fontFamily: font.ui, fontSize: 13, color: color.live, textAlign: "center", paddingVertical: 6 },
});
