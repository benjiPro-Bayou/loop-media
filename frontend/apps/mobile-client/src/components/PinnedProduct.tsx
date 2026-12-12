import { router } from "expo-router";
import { useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { money, useMyLiveProducts, usePinned, type PinTarget } from "../lib/shop";
import { color, font, radius } from "../lib/theme";
import { Sheet, SmallButton, Tile } from "./kit";
import { Icon } from "./ui";

/**
 * The product pinned on a video or LIVE stream (ADR 0038), as a card that
 * opens the product. The creator also gets Pin a product / Change.
 */
export function PinnedProduct({ target, id, mine, pollMs = 0 }: { target: PinTarget; id: string; mine: boolean; pollMs?: number }) {
  const { pin, pinProduct } = usePinned(target, id, pollMs);
  const products = useMyLiveProducts(mine);
  const [open, setOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  if (!pin && !(mine && products.length)) return null;
  const choose = async (product: string | null) => {
    setError(await pinProduct(product));
    setOpen(false);
  };
  return (
    <>
      {pin ? (
        <Pressable
          style={styles.card}
          onPress={() => router.push({ pathname: "/shop/[id]", params: { id: pin.product.id } })}
          accessibilityRole="button"
          accessibilityLabel={`Pinned product: ${pin.product.title}, ${money(pin.product.price)}`}
        >
          <Tile cover={pin.product.images[0]?.url} a11y={pin.product.title} style={styles.thumb} />
          <View style={{ flex: 1 }}>
            <Text style={styles.title} numberOfLines={1}>
              {pin.product.title}
            </Text>
            <Text style={styles.price}>{money(pin.product.price)}</Text>
          </View>
          {mine ? <SmallButton label="Change" tone="surface" onPress={() => setOpen(true)} /> : <Icon name="shopping-bag" size={20} tint={color.accent} />}
        </Pressable>
      ) : (
        <SmallButton label="Pin a product" icon="push-pin" tone="surface" onPress={() => setOpen(true)} style={{ alignSelf: "flex-start" }} />
      )}
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <Sheet visible={open} onClose={() => setOpen(false)} title="Pin a product" height="auto">
        <View style={{ gap: 8, paddingBottom: 16 }}>
          {products.map((p) => (
            <Pressable key={p.id} style={styles.option} onPress={() => void choose(p.id)} accessibilityRole="button" accessibilityState={{ selected: pin?.product.id === p.id }}>
              <Tile cover={p.images[0]?.url} a11y={p.title} style={styles.thumb} />
              <Text style={[styles.title, { flex: 1 }]} numberOfLines={2}>
                {p.title}
              </Text>
              {pin?.product.id === p.id ? <Icon name="check" size={20} tint={color.accent} /> : null}
            </Pressable>
          ))}
          {pin ? <SmallButton label="Unpin" tone="surface" onPress={() => void choose(null)} /> : null}
        </View>
      </Sheet>
    </>
  );
}

const styles = StyleSheet.create({
  card: { flexDirection: "row", alignItems: "center", gap: 10, backgroundColor: "rgba(26,25,23,0.92)", borderRadius: radius.md, padding: 8, maxWidth: 320 },
  thumb: { width: 44, height: 44 },
  title: { fontFamily: font.uiMedium, fontSize: 13, color: color.text },
  price: { fontFamily: font.uiBold, fontSize: 13, color: color.accent },
  option: { flexDirection: "row", alignItems: "center", gap: 10, minHeight: 52 },
  error: { fontFamily: font.uiBold, fontSize: 12, color: color.live },
});
