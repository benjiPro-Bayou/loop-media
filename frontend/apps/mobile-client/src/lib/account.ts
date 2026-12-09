import * as WebBrowser from "expo-web-browser";
import type { Server } from "./server";

// Password, two-step verification, passkeys, signed-in devices, personal
// details and account deletion are managed by Keycloak's account console,
// so the app opens it rather than copying those flows.
export function openAccountConsole(server: Server, section = "") {
  void WebBrowser.openBrowserAsync(`${server.oidcIssuer}/account${section ? `/${section}` : ""}`);
}
