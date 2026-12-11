import { ScrollView, StyleSheet, Text } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { ConversationRow } from "../../components/ConversationRow";
import { Empty, Header } from "../../components/kit";
import { Screen } from "../../components/ui";
import { useApi } from "../../lib/api";
import { useConversations } from "../../lib/inbox";
import { color, font } from "../../lib/theme";

// Message requests (OQ-N3 default, ADR 0013): conversations started by
// people the caller does not follow. Reading one does not tell the sender;
// accepting or replying moves it to the inbox.
export default function Requests() {
  const { me } = useApi();
  const insets = useSafeAreaInsets();
  const requests = useConversations(true);
  return (
    <Screen>
      <Header title="Message requests" />
      <ScrollView contentContainerStyle={{ paddingBottom: insets.bottom + 12 }}>
        <Text style={styles.note}>Messages from people you don’t follow. They move to your inbox when you accept or reply.</Text>
        {requests.items.length ? (
          requests.items.map((c) => <ConversationRow key={c.id} c={c} mine={c.last_message?.sender_id === me?.id} />)
        ) : requests.loading ? null : (
          <Empty icon="mark-email-read" title="No message requests" />
        )}
      </ScrollView>
    </Screen>
  );
}

const styles = StyleSheet.create({
  note: { fontFamily: font.ui, fontSize: 13, color: color.muted, paddingHorizontal: 14, paddingVertical: 10 },
});
