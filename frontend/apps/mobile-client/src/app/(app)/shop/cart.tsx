import { router } from "expo-router";
import { useState } from "react";
import { ActivityIndicator, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Empty, Header, Page, SectionLabel, Sheet, Tile } from "../../../components/kit";
import { Button, Icon, Notice, Screen } from "../../../components/ui";
import { bySeller, money, useCart, useCheckout, type Address } from "../../../lib/shop";
import { color, font, radius } from "../../../lib/theme";

// Screen G3 Cart: lines grouped by seller with quantity steppers. Each
// seller is checked out on its own (each ships its own order): the
// shipping address sheet, then the payment provider's page.
const EMPTY: Address = { name: "", phone: "", line1: "", line2: null, city: "", region: null, postal_code: null, country: "ET" };

export default function Cart() {
  const { lines, loading, setQuantity, refresh } = useCart();
  const checkout = useCheckout();
  const insets = useSafeAreaInsets();
  const groups = bySeller(lines);
  const [seller, setSeller] = useState<string | null>(null);
  const [address, setAddress] = useState<Address>(EMPTY);
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState<{ ok: boolean; text: string } | null>(null);
  const count = lines.reduce((n, l) => n + l.quantity, 0);

  const change = async (product: string, quantity: number) => {
    const err = await setQuantity(product, quantity);
    setNote(err ? { ok: false, text: err } : null);
  };
  const ready = address.name.trim() && address.phone.trim() && address.line1.trim() && address.city.trim() && /^[A-Z]{2}$/.test(address.country);
  const pay = async () => {
    if (!seller) return;
    setBusy(true);
    const clean: Address = {
      ...address,
      name: address.name.trim(),
      phone: address.phone.trim(),
      line1: address.line1.trim(),
      city: address.city.trim(),
      line2: address.line2?.trim() || null,
      region: address.region?.trim() || null,
      postal_code: address.postal_code?.trim() || null,
    };
    const r = await checkout(seller, clean);
    setBusy(false);
    setSeller(null);
    await refresh();
    if (r.error) setNote({ ok: false, text: r.error });
    else if (r.order?.status === "paid") router.push({ pathname: "/shop/order/[id]", params: { id: r.order.id } });
    else if (r.order) setNote({ ok: true, text: "Your order is waiting for the payment. It appears in My orders once the payment is confirmed." });
  };
  const field = (key: keyof Address, label: string, opts: { optional?: boolean; max: number; caps?: boolean; phone?: boolean }) => (
    <View style={styles.box}>
      <Text style={styles.label}>
        {label}
        {opts.optional ? " (optional)" : ""}
      </Text>
      <TextInput
        style={styles.input}
        value={address[key] ?? ""}
        onChangeText={(v) => setAddress((a) => ({ ...a, [key]: opts.caps ? v.toUpperCase() : v }))}
        maxLength={opts.max}
        autoCapitalize={opts.caps ? "characters" : "words"}
        keyboardType={opts.phone ? "phone-pad" : "default"}
        accessibilityLabel={label}
        placeholderTextColor={color.muted}
      />
    </View>
  );

  return (
    <Screen>
      <Header title={`Cart (${count})`} />
      <Page>
        {loading ? <ActivityIndicator accessibilityLabel="Loading" color={color.text} /> : null}
        {!loading && lines.length === 0 ? (
          <Empty icon="shopping-cart" title="Your cart is empty" detail="Products you add appear here.">
            <Button label="Browse the Shop" onPress={() => router.replace("/shop")} style={{ marginTop: 12 }} />
          </Empty>
        ) : null}
        {note ? <Notice tone={note.ok ? "ok" : "error"} title={note.text} /> : null}
        {groups.map((g) => (
          <View key={g.sellerId} style={styles.group}>
            <View style={styles.sellerRow}>
              <Icon name="storefront" size={20} tint={color.text2} />
              <Text style={styles.seller}>{g.sellerName}</Text>
            </View>
            {g.lines.map((l) => (
              <View key={l.product.id} style={styles.line}>
                <Tile cover={l.product.images[0]?.url} a11y={l.product.title} style={styles.thumb} onPress={() => router.push({ pathname: "/shop/[id]", params: { id: l.product.id } })} />
                <View style={{ flex: 1, gap: 6 }}>
                  <Text style={styles.title} numberOfLines={2}>
                    {l.product.title}
                  </Text>
                  <Text style={styles.price}>{money(l.product.price)}</Text>
                  {l.product.status !== "live" ? <Text style={styles.warn}>No longer on sale</Text> : l.quantity > l.product.stock ? <Text style={styles.warn}>Only {l.product.stock} left</Text> : null}
                </View>
                <View style={styles.stepper}>
                  <Pressable onPress={() => void change(l.product.id, l.quantity - 1)} accessibilityRole="button" accessibilityLabel={l.quantity === 1 ? `Remove ${l.product.title}` : "One fewer"} style={styles.step}>
                    <Icon name={l.quantity === 1 ? "delete-outline" : "remove"} size={18} />
                  </Pressable>
                  <Text style={styles.qty}>{l.quantity}</Text>
                  <Pressable onPress={() => void change(l.product.id, l.quantity + 1)} accessibilityRole="button" accessibilityLabel="One more" style={styles.step} disabled={l.quantity >= 99}>
                    <Icon name="add" size={18} />
                  </Pressable>
                </View>
              </View>
            ))}
            <View style={styles.totalRow}>
              <View>
                <Text style={styles.label}>Total from {g.sellerName}</Text>
                <Text style={styles.total}>{money(g.total)}</Text>
              </View>
              <Button label="Checkout" onPress={() => setSeller(g.sellerId)} style={{ minWidth: 140 }} />
            </View>
          </View>
        ))}
        {groups.length > 1 ? <Text style={styles.label}>Each shop ships its own order, so you check out one shop at a time.</Text> : null}
      </Page>
      <Sheet visible={!!seller} onClose={() => setSeller(null)} title="Shipping address" height="auto">
        <View style={{ gap: 8, paddingBottom: Math.max(insets.bottom, 16) }}>
          {field("name", "Full name", { max: 100 })}
          {field("phone", "Phone", { max: 30, phone: true })}
          {field("line1", "Address", { max: 200 })}
          {field("line2", "Apartment, floor", { optional: true, max: 200 })}
          {field("city", "City", { max: 100 })}
          <View style={{ flexDirection: "row", gap: 8 }}>
            <View style={{ flex: 1 }}>{field("region", "Region", { optional: true, max: 100 })}</View>
            <View style={{ width: 110 }}>{field("country", "Country", { max: 2, caps: true })}</View>
          </View>
          <Text style={styles.label}>Only you and the seller see this address. You pay on the payment provider’s page; Loop never sees your card or mobile money details.</Text>
          <Button label={busy ? "Waiting for payment…" : "Continue to payment"} onPress={() => void pay()} disabled={!ready} busy={busy} />
        </View>
      </Sheet>
    </Screen>
  );
}

const styles = StyleSheet.create({
  group: { backgroundColor: color.surface, borderRadius: radius.md, padding: 12, gap: 12 },
  sellerRow: { flexDirection: "row", alignItems: "center", gap: 8, paddingBottom: 8, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: color.line },
  seller: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  line: { flexDirection: "row", gap: 12, alignItems: "center" },
  thumb: { width: 72, height: 72 },
  title: { fontFamily: font.uiMedium, fontSize: 14, color: color.text },
  price: { fontFamily: font.uiBold, fontSize: 14, color: color.accent },
  warn: { fontFamily: font.uiBold, fontSize: 12, color: color.live },
  stepper: { flexDirection: "row", alignItems: "center", backgroundColor: color.surface3, borderRadius: radius.sm },
  step: { width: 36, height: 44, alignItems: "center", justifyContent: "center" },
  qty: { fontFamily: font.uiBold, fontSize: 14, color: color.text, minWidth: 20, textAlign: "center" },
  totalRow: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", paddingTop: 8, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: color.line },
  total: { fontFamily: font.display, fontSize: 22, color: color.text },
  label: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  box: { backgroundColor: color.surface2, borderRadius: radius.sm, paddingHorizontal: 12, paddingTop: 6 },
  input: { fontFamily: font.ui, fontSize: 14, color: color.text, paddingVertical: 8 },
});
