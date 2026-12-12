import { useState } from "react";
import { ActivityIndicator, Pressable, StyleSheet, Text, View } from "react-native";
import { Empty, Header, Page, SectionLabel, Tabs } from "../../components/kit";
import { Icon, Screen } from "../../components/ui";
import { price, useBuyCoins, useCoinHistory, usePacks, useWallet, type CoinPack } from "../../lib/coins";
import { color, font, radius } from "../../lib/theme";

// Coins (ADR 0034): balance, buying a pack on the payment provider's own
// checkout page, and the wallet history. Prices in birr first (Sol, 12 Dec
// 2026), with USD for buyers abroad.
const CURRENCIES = ["ETB", "USD"] as const;
const KIND: Record<string, string> = {
  purchase: "Bought",
  gift_sent: "Gift sent",
  refund: "Refunded",
  chargeback: "Payment taken back by your bank",
  gift_reversed: "Gift returned",
  adjustment: "Adjusted by Loop",
};

export default function Coins() {
  const [currency, setCurrency] = useState<(typeof CURRENCIES)[number]>("ETB");
  const { coins, refresh } = useWallet();
  const { packs, loading } = usePacks(currency);
  const buy = useBuyCoins();
  const [busy, setBusy] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [tick, setTick] = useState(0);
  const history = useCoinHistory(tick);

  const purchase = async (p: CoinPack) => {
    setBusy(p.id);
    setMessage(null);
    const err = await buy(p);
    setBusy(null);
    setMessage(err ?? `${p.coins.toLocaleString("en")} coins added.`);
    await refresh();
    setTick((t) => t + 1);
  };

  return (
    <Screen>
      <Header title="Coins" />
      <Page>
        <View style={styles.balance} accessibilityLabel={`Balance ${coins ?? 0} coins`}>
          <Icon name="monetization-on" size={30} tint={color.accent} />
          <Text style={styles.balanceText}>{coins === null ? "—" : coins.toLocaleString("en")}</Text>
          <Text style={styles.muted}>coins</Text>
        </View>
        {coins !== null && coins < 0 ? (
          <Text style={styles.muted}>
            A refunded or reversed payment left you owing {(-coins).toLocaleString("en")} coins. Your next purchase pays this first; gifts are paused until then.
          </Text>
        ) : null}
        {message ? (
          <Text style={styles.message} accessibilityLiveRegion="polite">
            {message}
          </Text>
        ) : null}
        <SectionLabel>Get coins</SectionLabel>
        <Tabs tabs={CURRENCIES} value={currency} onChange={setCurrency} stretch />
        {loading ? <ActivityIndicator color={color.text} /> : null}
        {!loading && packs.length === 0 ? <Empty icon="monetization-on" title="Coins aren’t on sale" detail={`No coin packs are priced in ${currency} right now.`} /> : null}
        <View style={styles.grid}>
          {packs.map((p) => (
            <Pressable
              key={p.id}
              style={[styles.pack, busy === p.id && { opacity: 0.6 }]}
              disabled={!!busy}
              onPress={() => void purchase(p)}
              accessibilityRole="button"
              accessibilityLabel={`Buy ${p.coins} coins for ${price(p.price)}`}
            >
              <Icon name="monetization-on" size={22} tint={color.accent} />
              <Text style={styles.packCoins}>{p.coins.toLocaleString("en")}</Text>
              <Text style={styles.packPrice}>{busy === p.id ? "Waiting…" : price(p.price)}</Text>
            </Pressable>
          ))}
        </View>
        <Text style={styles.muted}>You pay on the payment provider’s page; Loop never sees your card or mobile money details. Coins don’t expire and can’t be cashed out. You must be 18 or older to buy coins.</Text>
        <SectionLabel>History</SectionLabel>
        {history.length === 0 ? <Text style={styles.muted}>No coins bought or spent yet.</Text> : null}
        {history.map((t) => (
          <View key={t.id} style={styles.row}>
            <Text style={styles.rowText}>{KIND[t.kind] ?? t.kind}</Text>
            <Text style={styles.muted}>{new Date(t.created_at).toLocaleDateString([], { month: "short", day: "numeric" })}</Text>
            <Text style={[styles.rowAmount, { color: t.coins > 0 ? color.accent : color.text }]}>
              {t.coins > 0 ? "+" : ""}
              {t.coins.toLocaleString("en")}
            </Text>
          </View>
        ))}
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  balance: { flexDirection: "row", alignItems: "center", gap: 8, backgroundColor: color.surface, borderRadius: radius.md, padding: 16 },
  balanceText: { fontFamily: font.display, fontSize: 32, color: color.text },
  muted: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  message: { fontFamily: font.uiBold, fontSize: 13, color: color.text },
  grid: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  pack: { flexBasis: "31%", flexGrow: 1, alignItems: "center", gap: 4, backgroundColor: color.surface, borderRadius: radius.md, paddingVertical: 14, minHeight: 48 },
  packCoins: { fontFamily: font.uiBold, fontSize: 16, color: color.text },
  packPrice: { fontFamily: font.ui, fontSize: 12, color: color.text2 },
  row: { flexDirection: "row", alignItems: "center", gap: 10, paddingVertical: 8, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: color.line },
  rowText: { flex: 1, fontFamily: font.ui, fontSize: 14, color: color.text },
  rowAmount: { fontFamily: font.uiBold, fontSize: 14, minWidth: 64, textAlign: "right" },
});
