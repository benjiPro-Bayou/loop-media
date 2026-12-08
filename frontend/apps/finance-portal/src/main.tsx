import { loadPortalConfig, PortalAuth } from "@loop/auth/portal";
import "@loop/ui/styles.css";
import "@loop/ui/ops.css";
import { createRoot } from "react-dom/client";
import { ApiProvider } from "./api";
import { PayoutsPage } from "./PayoutsPage";

const config = await loadPortalConfig({
  apiBaseUrl: "http://localhost:8080/v1",
  oidcAuthority: "http://localhost:8080/auth/realms/loop",
  oidcClientId: "finance-portal",
});

// No StrictMode: the OIDC code callback must be handled exactly once.
createRoot(document.getElementById("root")!).render(
  <PortalAuth config={config} role="finance">
    <ApiProvider baseUrl={config.apiBaseUrl}>
      <PayoutsPage />
    </ApiProvider>
  </PortalAuth>,
);
