import { router } from "expo-router";
import { useState } from "react";
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { Chip, Empty, Header, IconButton, SearchField, Tile } from "../../../components/kit";
import { Screen } from "../../../components/ui";
import { CATEGORIES, money, useCart, useProducts, type Product } from "../../../lib/shop";
import { color, font, radius } from "../../../lib/theme";

// Screen 20 Shop: search, categories and a two-column product grid, with
// the cart in the header.
export default function Shop() {
  const [q, setQ] = useState("");
  const [category, setCategory] = useState("");
  const { items, loading } = useProducts(q, category);
  const { lines } = useCart();
  const count = lines.reduce((n, l) => n + l.quantity, 0);
  return (
    <Screen>
      <Header
        center={<SearchField value={q} onChange={setQ} placeholder="Search Loop Shop" style={{ flex: 1 }} />}
        right={
          <View>
            <IconButton icon="shopping-cart" label={`Cart, ${count} items`} onPress={() => router.push("/shop/cart")} />
            {count > 0 ? (
              <View style={styles.badge} pointerEvents="none">
                <Text style={styles.badgeText}>{count > 99 ? "99+" : count}</Text>
              </View>
            ) : null}
          </View>
        }
      />
      <ScrollView contentContainerStyle={{ paddingBottom: 32 }} keyboardShouldPersistTaps="handled">
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.cats}>
          {CATEGORIES.map((c) => (
            <Chip key={c.id || "all"} label={c.label} selected={category === c.id} onPress={() => setCategory(c.id)} />
          ))}
        </ScrollView>
        <Pressable style={styles.ordersLink} onPress={() => router.push("/shop/orders")} accessibilityRole="button">
          <Text style={styles.ordersText}>My orders</Text>
        </Pressable>
        {loading ? <ActivityIndicator accessibilityLabel="Loading" color={color.text} style={{ marginTop: 24 }} /> : null}
        {!loading && items.length === 0 ? (
          <Empty icon="storefront" title={q ? "Nothing matches" : "Nothing on sale yet"} detail={q ? "Try other words or another category." : "Products appear here once sellers list them."} />
        ) : null}
        <View style={styles.grid}>
          {items.map((p) => (
            <ProductCard key={p.id} p={p} />
          ))}
        </View>
      </ScrollView>
    </Screen>
  );
}

function ProductCard({ p }: { p: Product }) {
  return (
    <Pressable
      style={styles.card}
      onPress={() => router.push({ pathname: "/shop/[id]", params: { id: p.id } })}
      accessibilityRole="button"
      accessibilityLabel={`${p.title}, ${money(p.price)}`}
    >
      <Tile cover={p.images[0]?.url} a11y={p.title} style={styles.cover} />
      <View style={styles.cardBody}>
        <Text style={styles.title} numberOfLines={2}>
          {p.title}
        </Text>
        <Text style={styles.price}>{money(p.price)}</Text>
        <Text style={styles.meta} numberOfLines={1}>
          {p.sold > 0 ? `${p.sold.toLocaleString("en")} sold · ` : ""}
          {p.seller_name}
        </Text>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  cats: { gap: 8, paddingHorizontal: 16, paddingVertical: 8 },
  ordersLink: { alignSelf: "flex-end", paddingHorizontal: 16, paddingVertical: 8, minHeight: 44, justifyContent: "center" },
  ordersText: { fontFamily: font.uiBold, fontSize: 13, color: color.accent },
  grid: { flexDirection: "row", flexWrap: "wrap", gap: 8, paddingHorizontal: 10 },
  card: { width: "48.5%", backgroundColor: color.surface, borderRadius: radius.md, overflow: "hidden" },
  cover: { width: "100%", aspectRatio: 1, borderRadius: 0 },
  cardBody: { padding: 10, gap: 4 },
  title: { fontFamily: font.uiMedium, fontSize: 14, color: color.text },
  price: { fontFamily: font.uiBold, fontSize: 16, color: color.accent },
  meta: { fontFamily: font.ui, fontSize: 11, color: color.muted },
  badge: { position: "absolute", top: 2, right: 0, minWidth: 18, height: 18, borderRadius: 9, backgroundColor: color.live, alignItems: "center", justifyContent: "center", paddingHorizontal: 4 },
  badgeText: { fontFamily: font.uiBold, fontSize: 10, color: color.text },
});
