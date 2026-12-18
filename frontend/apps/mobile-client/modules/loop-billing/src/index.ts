import { Platform } from "react-native";

// Google Play Billing for coin packs (ADR 0051). Android only: everywhere
// else, and in builds without the native module (Expo Go, web), billing is
// null and the app uses the hosted checkout.

export type PlayPurchase = { token: string; productId: string | null; pending: boolean };

export type Billing = {
  prices(ids: string[]): Promise<Record<string, string>>;
  buy(productId: string, accountId: string): Promise<PlayPurchase | null>;
  owned(): Promise<PlayPurchase[]>;
};

function load(): Billing | null {
  if (Platform.OS !== "android") return null;
  try {
    // eslint-disable-next-line @typescript-eslint/no-require-imports
    const { requireOptionalNativeModule } = require("expo-modules-core") as typeof import("expo-modules-core");
    return requireOptionalNativeModule<Billing>("LoopBilling");
  } catch {
    return null;
  }
}

export const billing: Billing | null = load();
