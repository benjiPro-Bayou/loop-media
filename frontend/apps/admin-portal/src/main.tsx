import { loadPortalConfig, PortalAuth } from "@loop/auth/portal";
import "@loop/ui/styles.css";
import "@loop/ui/ops.css";
import { createRoot } from "react-dom/client";
import { ApiProvider } from "./api";
import { ConnectorsPage } from "./ConnectorsPage";

const config = await loadPortalConfig({
  apiBaseUrl: "http://localhost:8080/v1",
  oidcAuthority: "http://localhost:8080/auth/realms/loop",
  oidcClientId: "admin-portal",
});

// No StrictMode: the OIDC code callback must be handled exactly once.
createRoot(document.getElementById("root")!).render(
  <PortalAuth config={config} role="admin">
    <ApiProvider baseUrl={config.apiBaseUrl}>
      <ConnectorsPage />
    </ApiProvider>
  </PortalAuth>,
);
