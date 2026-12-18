import { unwrap, type Schemas } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import * as WebBrowser from "expo-web-browser";
import { useCallback, useEffect, useState } from "react";
import type { IconName } from "../components/ui";
import { billing, type PlayPurchase } from "../../modules/loop-billing/src";
import { useApi } from "./api";
import { usePoll } from "./inbox";

// Coins and LIVE gifts (ADR 0034, ADR 0035). Coins are bought on the
// payment provider's own checkout page (Loop never sees card or mobile
// money details); the app opens it in an in-app browser and polls the
// purchase until the provider confirms.
export type CoinPack = Schemas["CoinPack"];
export type Gift = Schemas["Gift"];
export type CoinTransaction = Schemas["CoinTransaction"];
export type Earnings = Schemas["GiftEarnings"];

const PURCHASE_POLL_MS = 2_000;
const PURCHASE_WAIT_MS = 120_000;

/** Material Symbols names from the server as the app's icon names. */
export function giftIcon(name: string): IconName {
  return name.replace(/_/g, "-") as IconName;
}

/** Colours of the design's gift sheet, by gift name. */
export const GIFT_TINT: Record<string, string> = {
  Rose: "#ff6367",
  Coffee: "#e0b07a",
  Star: "#f2c94c",
  Rocket: "#c4f252",
  Crown: "#f2c94c",
  Galaxy: "#b69cff",
};

/** "15900" ETB → "ETB 159.00" (every currency on the price list has 2 decimals). */
export function price(p: Schemas["Money"]): string {
  const whole = Math.floor(p.minor_units / 100).toLocaleString("en");
  return `${p.currency} ${whole}.${String(p.minor_units % 100).padStart(2, "0")}`;
}

/** The caller's coins; refresh after spending or buying. */
export function useWallet(enabled = true): { coins: number | null; refresh: () => Promise<void> } {
  const { api, me } = useApi();
  const [coins, setCoins] = useState<number | null>(null);
  const refresh = usePoll(
    async () => {
      try {
        setCoins(unwrap(await api.GET("/coins/wallet")).coins);
      } catch {
        // Keep the last balance; the next poll retries.
      }
    },
    60_000,
    enabled && !!me,
  );
  return { coins, refresh };
}

/** The gift catalogue (loaded once). */
export function useGifts(enabled = true): Gift[] {
  const { api, me } = useApi();
  const [gifts, setGifts] = useState<Gift[]>([]);
  useEffect(() => {
    if (!enabled || !me) return;
    api
      .GET("/coins/gifts")
      .then((r) => setGifts(unwrap(r).items))
      .catch(() => undefined);
  }, [api, me, enabled]);
  return gifts;
}

/** Sends count gifts; returns the new balance, or a message to show. */
export function useSendGift(streamId: string): (gift: Gift, count?: number) => Promise<{ balance?: number; error?: string }> {
  const { api } = useApi();
  return useCallback(
    async (gift: Gift, count = 1) => {
      const r = await api.POST("/live/streams/{stream_id}/gifts", {
        params: { path: { stream_id: streamId }, header: { "Idempotency-Key": Crypto.randomUUID() } },
        body: { gift_id: gift.id, count },
      });
      if (r.error) return { error: r.error.detail ?? r.error.title };
      return { balance: r.data.balance };
    },
    [api, streamId],
  );
}

/** Coin packs on sale in one currency. */
export function usePacks(currency: string): { packs: CoinPack[]; loading: boolean } {
  const { api, me } = useApi();
  const [packs, setPacks] = useState<CoinPack[]>([]);
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    if (!me) return;
    setLoading(true);
    api
      .GET("/coins/packs", { params: { query: { currency } } })
      .then((r) => setPacks(unwrap(r).items))
      .catch(() => setPacks([]))
      .finally(() => setLoading(false));
  }, [api, me, currency]);
  return { packs, loading };
}

/**
 * Buys a pack: opens the provider's checkout, then waits for the provider
 * to confirm. Resolves to null when the coins arrived, else a message.
 */
export function useBuyCoins(): (pack: CoinPack) => Promise<string | null> {
  const { api } = useApi();
  return useCallback(
    async (pack: CoinPack) => {
      const r = await api.POST("/coins/purchases", {
        params: { header: { "Idempotency-Key": Crypto.randomUUID() } },
        body: { pack_id: pack.id },
      });
      if (r.error) return r.error.detail ?? r.error.title;
      const purchase = r.data;
      if (purchase.checkout_url) await WebBrowser.openBrowserAsync(purchase.checkout_url);
      const until = Date.now() + PURCHASE_WAIT_MS;
      while (Date.now() < until) {
        const s = await api.GET("/coins/purchases/{purchase_id}", { params: { path: { purchase_id: purchase.id } } });
        if (s.data?.status === "completed") return null;
        if (s.data?.status === "failed") return s.data.failure_reason === "declined" ? "The payment was declined." : "The payment did not go through.";
        await new Promise((res) => setTimeout(res, PURCHASE_POLL_MS));
      }
      return "Still waiting for the payment. Your coins will appear once it is confirmed.";
    },
    [api],
  );
}

/** Google Play's local price for a pack, when the app sells through Play. */
export type PlayPack = CoinPack & { playPrice: string };

/** Same as PlayAccountID on the server: sha256("loop-play:" + user id), hex. */
export function playAccountId(userId: string): Promise<string> {
  return Crypto.digestStringAsync(Crypto.CryptoDigestAlgorithm.SHA256, `loop-play:${userId}`);
}

/**
 * Packs sold through Google Play (ADR 0051): on Android, when the server
 * takes Play purchases and Play knows the products. null means use the
 * hosted checkout instead.
 */
export function usePlayPacks(): PlayPack[] | null {
  const { api, me } = useApi();
  const [packs, setPacks] = useState<PlayPack[] | null>(null);
  useEffect(() => {
    if (!billing || !me) return;
    let live = true;
    (async () => {
      const list = unwrap(await api.GET("/coins/packs", { params: { query: { currency: "USD" } } })).items.filter((p) => p.play_product_id);
      if (!list.length) return;
      const prices = await billing.prices(list.map((p) => p.play_product_id as string));
      const sold = list.flatMap((p): PlayPack[] => {
        const local = prices[p.play_product_id as string];
        return local ? [{ ...p, playPrice: local }] : [];
      });
      if (live && sold.length) setPacks(sold);
    })().catch(() => undefined);
    return () => {
      live = false;
    };
  }, [api, me]);
  return packs;
}

/** Hands a Play purchase to Loop, retrying while Google or Loop is unreachable. */
function useRedeem(): (p: PlayPurchase) => Promise<string | null> {
  const { api } = useApi();
  return useCallback(
    async (p: PlayPurchase) => {
      if (p.pending) return "Google Play is waiting for your payment. Your coins arrive when it clears.";
      if (!p.productId) return "This purchase is not a coin pack.";
      for (let attempt = 0; attempt < 4; attempt++) {
        const r = await api.POST("/coins/play-purchases", { body: { product_id: p.productId, purchase_token: p.token } });
        if (!r.error) return null;
        if (r.response.status !== 503) return r.error.detail ?? r.error.title;
        await new Promise((res) => setTimeout(res, 2_000 * (attempt + 1)));
      }
      return "Your payment went through but Loop could not add the coins yet. They will be added the next time you open Coins.";
    },
    [api],
  );
}

/** Redeems Play purchases a crash or a pending payment left behind; resolves to how many were added. */
export function useRedeemOwned(): () => Promise<number> {
  const redeem = useRedeem();
  return useCallback(async () => {
    if (!billing) return 0;
    let added = 0;
    for (const p of await billing.owned().catch(() => [])) {
      if (!p.pending && (await redeem(p)) === null) added++;
    }
    return added;
  }, [redeem]);
}

/** Buys a pack through Google Play and redeems it. Resolves to null when the coins arrived, else a message. */
export function useBuyPlay(): (pack: PlayPack) => Promise<string | null> {
  const { me } = useApi();
  const redeem = useRedeem();
  return useCallback(
    async (pack: PlayPack) => {
      if (!billing || !me) return "Google Play is not available.";
      let p: PlayPurchase | null;
      try {
        p = await billing.buy(pack.play_product_id as string, await playAccountId(me.id));
      } catch (e) {
        return e instanceof Error && e.message ? e.message : "Google Play could not start the purchase.";
      }
      if (!p) return "Purchase cancelled.";
      return redeem(p);
    },
    [me, redeem],
  );
}

/** The caller's wallet history, newest first (first page). */
export function useCoinHistory(key: number): CoinTransaction[] {
  const { api, me } = useApi();
  const [items, setItems] = useState<CoinTransaction[]>([]);
  useEffect(() => {
    if (!me) return;
    api
      .GET("/coins/wallet/transactions", { params: { query: { limit: 30 } } })
      .then((r) => setItems(unwrap(r).items))
      .catch(() => undefined);
  }, [api, me, key]);
  return items;
}

/** The caller's gift earnings as a creator. */
export function useEarnings(): Earnings | null {
  const { api, me } = useApi();
  const [e, setE] = useState<Earnings | null>(null);
  useEffect(() => {
    if (!me) return;
    api
      .GET("/coins/earnings")
      .then((r) => setE(unwrap(r)))
      .catch(() => undefined);
  }, [api, me]);
  return e;
}
