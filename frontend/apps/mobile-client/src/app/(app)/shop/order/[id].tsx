import { useLocalSearchParams } from "expo-router";
import * as WebBrowser from "expo-web-browser";
import { useState } from "react";
import { ActivityIndicator, StyleSheet, Text, TextInput, View } from "react-native";
import { Chip, Header, Page, SectionLabel, Tile } from "../../../../components/kit";
import { Button, Notice, Screen } from "../../../../components/ui";
import { money, ORDER_STATUS, RETURN_REASONS, RETURN_STATUS, useOrder, type OrderAction } from "../../../../lib/shop";
import { color, font, radius } from "../../../../lib/theme";

// One order for its buyer: items, tracking, and the buyer's actions
// (pay, cancel before shipping, confirm it arrived, return within 7 days).
const RETURN_DAYS = 7;

export default function OrderDetail() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { order, error, act } = useOrder(id);
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<string | null>(null);
  const [returning, setReturning] = useState(false);
  const [reason, setReason] = useState<(typeof RETURN_REASONS)[number]["id"] | null>(null);
  const [details, setDetails] = useState("");
  const [carrier, setCarrier] = useState("");
  const [tracking, setTracking] = useState("");

  const run = async (a: OrderAction) => {
    setBusy(true);
    setNote(await act(a));
    setBusy(false);
    setReturning(false);
  };
  if (error) {
    return (
      <Screen>
        <Header title="Order" />
        <Page>
          <Notice title="This order isn’t available" detail={error} />
        </Page>
      </Screen>
    );
  }
  if (!order) {
    return (
      <Screen style={{ justifyContent: "center" }}>
        <ActivityIndicator accessibilityLabel="Loading" color={color.text} />
      </Screen>
    );
  }
  const a = order.address;
  const returnOpen = order.status === "delivered" && !order.return && order.delivered_at && Date.now() - Date.parse(order.delivered_at) < RETURN_DAYS * 86_400_000;
  const trackingOk = carrier.trim().length >= 2 && /^[A-Za-z0-9._-]{4,40}$/.test(tracking);

  return (
    <Screen>
      <Header title="Order" />
      <Page>
        <View style={styles.card}>
          <Text style={styles.status}>{order.return ? RETURN_STATUS[order.return.status] : ORDER_STATUS[order.status]}</Text>
          <Text style={styles.muted}>
            From {order.seller_name} · ordered {new Date(order.created_at).toLocaleDateString([], { month: "short", day: "numeric" })}
          </Text>
          {order.tracking_number ? (
            <Text style={styles.body}>
              {order.carrier} · tracking {order.tracking_number}
            </Text>
          ) : null}
          {order.cancel_reason && (order.status === "cancelled" || order.status === "refunded") ? <Text style={styles.muted}>Reason: {order.cancel_reason.replace(/_/g, " ")}</Text> : null}
          {order.return?.seller_note ? <Text style={styles.body}>Seller: “{order.return.seller_note}”</Text> : null}
        </View>
        {note ? <Notice title={note} /> : null}

        <SectionLabel>Items</SectionLabel>
        {order.items.map((it) => (
          <View key={it.product_id} style={styles.line}>
            <Tile cover={it.image_url ?? undefined} a11y={it.title} style={styles.thumb} />
            <View style={{ flex: 1 }}>
              <Text style={styles.body} numberOfLines={2}>
                {it.title}
              </Text>
              <Text style={styles.muted}>
                {it.quantity} × {money(it.price)}
              </Text>
            </View>
          </View>
        ))}
        <View style={[styles.line, { justifyContent: "space-between" }]}>
          <Text style={styles.body}>Total</Text>
          <Text style={styles.total}>{money(order.total)}</Text>
        </View>

        <SectionLabel>Ships to</SectionLabel>
        <Text style={styles.body}>
          {[a.name, a.phone, a.line1, a.line2, [a.city, a.region, a.postal_code].filter(Boolean).join(", "), a.country].filter(Boolean).join("\n")}
        </Text>

        {order.status === "pending_payment" && order.checkout_url ? <Button label="Pay now" onPress={() => void WebBrowser.openBrowserAsync(order.checkout_url!)} /> : null}
        {order.status === "shipped" ? <Button label="I got it" onPress={() => void run({ kind: "received" })} busy={busy} /> : null}
        {order.status === "pending_payment" || order.status === "paid" ? (
          <Button label="Cancel order" variant="secondary" onPress={() => void run({ kind: "cancel" })} busy={busy} />
        ) : null}
        {order.status === "paid" ? <Text style={styles.muted}>Cancelling a paid order refunds it in full.</Text> : null}

        {returnOpen && !returning ? <Button label="Return this order" variant="secondary" onPress={() => setReturning(true)} /> : null}
        {returning ? (
          <View style={{ gap: 8 }}>
            <SectionLabel>Why are you returning it?</SectionLabel>
            <View style={styles.chips}>
              {RETURN_REASONS.map((r) => (
                <Chip key={r.id} label={r.label} selected={reason === r.id} onPress={() => setReason(r.id)} />
              ))}
            </View>
            <View style={styles.box}>
              <TextInput
                style={[styles.input, { minHeight: 80, textAlignVertical: "top" }]}
                value={details}
                onChangeText={setDetails}
                maxLength={1000}
                multiline
                placeholder="Anything the seller should know (optional)"
                placeholderTextColor={color.muted}
                accessibilityLabel="Details"
              />
            </View>
            <Button label="Ask the seller" onPress={() => reason && void run({ kind: "return", reason, details: details.trim() || undefined })} disabled={!reason} busy={busy} />
          </View>
        ) : null}
        {order.return?.status === "approved" ? (
          <View style={{ gap: 8 }}>
            <SectionLabel>Send it back</SectionLabel>
            <View style={styles.box}>
              <TextInput style={styles.input} value={carrier} onChangeText={setCarrier} maxLength={40} placeholder="Carrier, like EMS Ethiopia" placeholderTextColor={color.muted} accessibilityLabel="Carrier" />
            </View>
            <View style={styles.box}>
              <TextInput style={styles.input} value={tracking} onChangeText={setTracking} maxLength={40} autoCapitalize="characters" placeholder="Tracking number" placeholderTextColor={color.muted} accessibilityLabel="Tracking number" />
            </View>
            <Button label="I sent it back" onPress={() => void run({ kind: "return-shipment", carrier: carrier.trim(), tracking_number: tracking })} disabled={!trackingOk} busy={busy} />
            <Text style={styles.muted}>You are refunded in full once the seller gets it.</Text>
          </View>
        ) : null}
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  card: { backgroundColor: color.surface, borderRadius: radius.md, padding: 14, gap: 6 },
  status: { fontFamily: font.display, fontSize: 20, color: color.text },
  muted: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  body: { fontFamily: font.ui, fontSize: 14, color: color.text2, lineHeight: 20 },
  line: { flexDirection: "row", alignItems: "center", gap: 12 },
  thumb: { width: 56, height: 56 },
  total: { fontFamily: font.uiBold, fontSize: 16, color: color.text },
  chips: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  box: { backgroundColor: color.surface, borderRadius: radius.sm, paddingHorizontal: 12 },
  input: { fontFamily: font.ui, fontSize: 14, color: color.text, paddingVertical: 10 },
});
