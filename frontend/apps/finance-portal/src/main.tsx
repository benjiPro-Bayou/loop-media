import { loadPortalConfig, PortalAuth } from "@loop/auth/portal";
import "@loop/ui/styles.css";
import "@loop/ui/ops.css";
import "./finance.css";
import { navigate, useLocation } from "@loop/ui/ops";
import { useEffect } from "react";
import { createRoot } from "react-dom/client";
import { AdBillingPage } from "./AdBillingPage";
import { ApiProvider } from "./api";
import { CoinsPage } from "./CoinsPage";
import { JournalPage } from "./JournalPage";
import { OverviewPage } from "./OverviewPage";
import { PayeesPage } from "./PayeesPage";
import { PayoutsPage } from "./PayoutsPage";

const config = await loadPortalConfig({
  apiBaseUrl: "http://localhost:8080/v1",
  oidcAuthority: "http://localhost:8080/auth/realms/loop",
  oidcClientId: "finance-portal",
});

function Routes() {
  const { path } = useLocation();
  const page =
    path === "/" ? <OverviewPage /> : path === "/payouts" ? <PayoutsPage /> : path === "/payees" ? <PayeesPage /> : path === "/journal" ? (
      <JournalPage />
    ) : path === "/advertisers" ? (
      <AdBillingPage />
    ) : path === "/coins" ? (
      <CoinsPage />
    ) : null;
  useEffect(() => {
    if (!page) navigate("/");
  }, [page]);
  return page;
}

// No StrictMode: the OIDC code callback must be handled exactly once.
createRoot(document.getElementById("root")!).render(
  <PortalAuth config={config} role="finance">
    <ApiProvider baseUrl={config.apiBaseUrl}>
      <Routes />
    </ApiProvider>
  </PortalAuth>,
);
