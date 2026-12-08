// Loop design tokens for React Native. Same values as @loop/ui styles.css;
// React Native has no oklch(), so the accent and live colours are the
// sRGB equivalents of oklch(0.9 0.19 124) and oklch(0.7 0.19 22).
export const color = {
  bg: "#0f0e0d",
  surface: "#1a1917",
  surface2: "#1f1e1c",
  surface3: "#22211f",
  line: "#2a2826",
  line2: "#34322f",
  text: "#f4f2ee",
  text2: "#c9c5bc",
  muted: "#9a968d",
  muted2: "#7f7b73",
  accent: "#c4f252",
  onAccent: "#0f0e0d",
  live: "#ff6367",
} as const;

export const font = {
  display: "BricolageGrotesque_700Bold",
  ui: "InstrumentSans_400Regular",
  uiMedium: "InstrumentSans_500Medium",
  uiBold: "InstrumentSans_700Bold",
} as const;

export const radius = { sm: 8, md: 12, lg: 16, pill: 999 } as const;
