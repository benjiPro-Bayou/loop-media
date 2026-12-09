import Constants from "expo-constants";

interface Extra {
  apiBaseUrl: string;
  oidcIssuer: string;
  oidcClientId: string;
  /** Show labelled sample content where an API is not built yet (test builds). */
  previewData: boolean;
  /** Offline demo: no server, every API answered from bundled sample data (src/lib/mock.ts). */
  mockData: boolean;
}

// Public settings only (no secrets): app.json "extra", overridable per
// build with EXPO_PUBLIC_* variables.
const extra = (Constants.expoConfig?.extra ?? {}) as Partial<Extra>;
const mockData = process.env.EXPO_PUBLIC_MOCK_DATA === "1" || extra.mockData === true;
export const config: Extra = {
  apiBaseUrl: process.env.EXPO_PUBLIC_API_BASE_URL ?? extra.apiBaseUrl ?? "http://localhost:8080/v1",
  oidcIssuer: process.env.EXPO_PUBLIC_OIDC_ISSUER ?? extra.oidcIssuer ?? "http://localhost:8080/auth/realms/loop",
  oidcClientId: process.env.EXPO_PUBLIC_OIDC_CLIENT_ID ?? extra.oidcClientId ?? "mobile-client",
  previewData: process.env.EXPO_PUBLIC_PREVIEW_DATA === "1" || extra.previewData === true || mockData,
  mockData,
};
