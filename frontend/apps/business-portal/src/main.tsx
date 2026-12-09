import { loadPortalConfig, PortalAuth } from "@loop/auth/portal";
import "@loop/ui/styles.css";
import "@loop/ui/ops.css";
import "./ads.css";
import { navigate, useLocation } from "@loop/ui/ops";
import { useEffect } from "react";
import { createRoot } from "react-dom/client";
import { AdvertisersPage } from "./AdvertisersPage";
import { ApiProvider } from "./api";
import { CampaignsPage } from "./CampaignsPage";
import { AdsDataProvider } from "./data";
import { ReviewPage } from "./ReviewPage";

const config = await loadPortalConfig({
  apiBaseUrl: "http://localhost:8080/v1",
  oidcAuthority: "http://localhost:8080/auth/realms/loop",
  oidcClientId: "business-portal",
});

function Routes() {
  const { path } = useLocation();
  const page = path === "/" ? <ReviewPage /> : path === "/advertisers" ? <AdvertisersPage /> : path === "/campaigns" ? <CampaignsPage /> : null;
  useEffect(() => {
    if (!page) navigate("/");
  }, [page]);
  return page;
}

// No StrictMode: the OIDC code callback must be handled exactly once.
createRoot(document.getElementById("root")!).render(
  <PortalAuth config={config} role="ads">
    <ApiProvider baseUrl={config.apiBaseUrl}>
      <AdsDataProvider>
        <Routes />
      </AdsDataProvider>
    </ApiProvider>
  </PortalAuth>,
);
