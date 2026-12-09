import * as WebBrowser from "expo-web-browser";
import { Alert } from "react-native";
import { mock } from "./mock";
import type { Server } from "./server";

// Password, two-step verification, passkeys, signed-in devices, personal
// details and account deletion are managed by Keycloak's account console,
// so the app opens it rather than copying those flows.
export function openAccountConsole(server: Server, section = "") {
  if (mock) return Alert.alert("Not in the demo", "Account security is managed on a Loop server. This offline demo build has none.");
  void WebBrowser.openBrowserAsync(`${server.oidcIssuer}/account${section ? `/${section}` : ""}`);
}
