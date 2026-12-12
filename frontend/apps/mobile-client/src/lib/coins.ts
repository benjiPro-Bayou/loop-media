import { unwrap, type Schemas } from "@loop/api-client";
import * as Crypto from "expo-crypto";
import * as WebBrowser from "expo-web-browser";
import { useCallback, useEffect, useState } from "react";
import type { IconName } from "../components/ui";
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
