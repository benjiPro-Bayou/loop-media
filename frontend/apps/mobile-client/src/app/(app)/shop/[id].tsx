import { router, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { ActivityIndicator, Image, ScrollView, StyleSheet, Text, useWindowDimensions, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { goBack, IconButton } from "../../../components/kit";
import { Avatar, Button, Notice, Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { CATEGORIES, money, useCart, useProduct } from "../../../lib/shop";
import { color, font, radius } from "../../../lib/theme";

// Screen G2 Product detail: photos, price, title, seller and stock, with
// Add to cart and Buy now (which adds it and opens the cart).
export default function ProductDetail() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { product, error } = useProduct(id);
  const { me } = useApi();
  const { lines, setQuantity } = useCart();
  const { width } = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const [photo, setPhoto] = useState(0);
  const [note, setNote] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  if (error) {
    return (
      <Screen style={{ paddingTop: insets.top, padding: 16 }}>
        <IconButton icon="arrow-back-ios-new" label="Back" onPress={() => goBack("/shop")} />
        <Notice title="This product isn’t available" detail={error} />
      </Screen>
    );
  }
  if (!product) {
    return (
      <Screen style={{ justifyContent: "center" }}>
        <ActivityIndicator accessibilityLabel="Loading" color={color.text} />
      </Screen>
    );
  }
  const inCart = lines.find((l) => l.product.id === product.id)?.quantity ?? 0;
  const own = me?.id === product.seller_id;
  const canBuy = product.status === "live" && product.stock > inCart && !own;
  const add = async (thenCart: boolean) => {
    setBusy(true);
    const err = await setQuantity(product.id, inCart + 1);
    setBusy(false);
    if (err) setNote({ ok: false, text: err });
    else if (thenCart) router.push("/shop/cart");
    else setNote({ ok: true, text: "Added to your cart." });
  };
  const category = CATEGORIES.find((c) => c.id === product.category)?.label ?? product.category;

  return (
    <Screen>
      <ScrollView contentContainerStyle={{ paddingBottom: 24 }}>
        <View style={{ width, height: width * 0.95, backgroundColor: color.surface2 }}>
          <ScrollView
            horizontal
            pagingEnabled
            showsHorizontalScrollIndicator={false}
            onMomentumScrollEnd={(e) => setPhoto(Math.round(e.nativeEvent.contentOffset.x / width))}
          >
            {product.images.map((img, i) => (
              <Image key={img.id} source={{ uri: img.url }} style={{ width, height: width * 0.95 }} resizeMode="cover" accessibilityLabel={`Photo ${i + 1} of ${product.images.length}`} />
            ))}
          </ScrollView>
          <View style={[styles.topBar, { top: insets.top + 8 }]}>
            <IconButton icon="arrow-back-ios-new" label="Back" size={20} onPress={() => goBack("/shop")} style={styles.round} />
            <IconButton icon="shopping-cart" label="Cart" size={20} onPress={() => router.push("/shop/cart")} style={styles.round} />
          </View>
          {product.images.length > 1 ? (
            <View style={styles.dots}>
              {product.images.map((img, i) => (
                <View key={img.id} style={[styles.dot, i === photo && styles.dotOn]} />
              ))}
            </View>
          ) : null}
        </View>
        <View style={{ padding: 16, gap: 12 }}>
          <Text style={styles.price}>{money(product.price)}</Text>
          <Text style={styles.title}>{product.title}</Text>
          <Text style={styles.meta}>
            {category}
            {product.sold > 0 ? ` · ${product.sold.toLocaleString("en")} sold` : ""}
            {product.stock > 0 ? ` · ${product.stock} in stock` : " · Sold out"}
          </Text>
          <View style={styles.box}>
            <Avatar name={product.seller_name} size={36} />
            <View style={{ flex: 1 }}>
              <Text style={styles.seller}>{product.seller_name}</Text>
              <Text style={styles.meta}>Ships with tracking · returns within 7 days of delivery</Text>
            </View>
          </View>
          {product.description ? <Text style={styles.body}>{product.description}</Text> : null}
          {own ? <Text style={styles.meta}>This is your product. Manage it in Seller Center on the web.</Text> : null}
          {note ? <Notice tone={note.ok ? "ok" : "error"} title={note.text} /> : null}
        </View>
      </ScrollView>
      <View style={[styles.bar, { paddingBottom: Math.max(insets.bottom, 12) }]}>
        <Button label={inCart ? `In cart (${inCart}) · Add one` : "Add to cart"} variant="secondary" onPress={() => void add(false)} disabled={!canBuy} busy={busy} style={{ flex: 1 }} />
        <Button label="Buy now" onPress={() => void add(true)} disabled={!canBuy || busy} style={{ flex: 1 }} />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  topBar: { position: "absolute", left: 12, right: 12, flexDirection: "row", justifyContent: "space-between" },
  round: { backgroundColor: "rgba(15,14,13,0.6)", borderRadius: radius.pill, width: 40, height: 40, alignItems: "center", justifyContent: "center" },
  dots: { position: "absolute", bottom: 12, alignSelf: "center", flexDirection: "row", gap: 4 },
  dot: { width: 6, height: 6, borderRadius: 3, backgroundColor: "rgba(244,242,238,0.4)" },
  dotOn: { width: 16, backgroundColor: color.text },
  price: { fontFamily: font.display, fontSize: 28, color: color.accent },
  title: { fontFamily: font.uiBold, fontSize: 18, color: color.text, lineHeight: 24 },
  meta: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  body: { fontFamily: font.ui, fontSize: 14, color: color.text2, lineHeight: 20 },
  box: { flexDirection: "row", alignItems: "center", gap: 12, backgroundColor: color.surface, borderRadius: radius.md, padding: 12 },
  seller: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  bar: { flexDirection: "row", gap: 8, paddingHorizontal: 16, paddingTop: 10, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: color.line2, backgroundColor: color.bg },
});
