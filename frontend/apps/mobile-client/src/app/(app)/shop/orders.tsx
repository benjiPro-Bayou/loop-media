import { router } from "expo-router";
import { ActivityIndicator, Pressable, StyleSheet, Text, View } from "react-native";
import { Empty, Header, Page, Tile } from "../../../components/kit";
import { Screen } from "../../../components/ui";
import { money, ORDER_STATUS, RETURN_STATUS, useOrders } from "../../../lib/shop";
import { color, font, radius } from "../../../lib/theme";

// My orders: everything the caller bought, newest first.
export default function Orders() {
  const { items, loading } = useOrders();
  return (
    <Screen>
      <Header title="My orders" />
      <Page>
        {loading ? <ActivityIndicator accessibilityLabel="Loading" color={color.text} /> : null}
        {!loading && items.length === 0 ? <Empty icon="receipt-long" title="No orders yet" detail="Orders you place in the Shop appear here." /> : null}
        {items.map((o) => (
          <Pressable
            key={o.id}
            style={styles.card}
            onPress={() => router.push({ pathname: "/shop/order/[id]", params: { id: o.id } })}
            accessibilityRole="button"
            accessibilityLabel={`Order from ${o.seller_name}, ${ORDER_STATUS[o.status]}, ${money(o.total)}`}
          >
            <Tile cover={o.items[0]?.image_url ?? undefined} a11y={o.items[0]?.title} style={styles.thumb} />
            <View style={{ flex: 1, gap: 4 }}>
              <Text style={styles.seller}>{o.seller_name}</Text>
              <Text style={styles.title} numberOfLines={1}>
                {o.items.map((i) => (i.quantity > 1 ? `${i.quantity} × ${i.title}` : i.title)).join(", ")}
              </Text>
              <Text style={[styles.status, o.status === "cancelled" || o.status === "refunded" ? { color: color.muted } : null]}>
                {o.return ? RETURN_STATUS[o.return.status] : ORDER_STATUS[o.status]}
              </Text>
            </View>
            <Text style={styles.total}>{money(o.total)}</Text>
          </Pressable>
        ))}
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  card: { flexDirection: "row", gap: 12, alignItems: "center", backgroundColor: color.surface, borderRadius: radius.md, padding: 12 },
  thumb: { width: 56, height: 56 },
  seller: { fontFamily: font.uiBold, fontSize: 14, color: color.text },
  title: { fontFamily: font.ui, fontSize: 13, color: color.text2 },
  status: { fontFamily: font.uiBold, fontSize: 12, color: color.accent },
  total: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
});
