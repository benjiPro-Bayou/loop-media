import { rolesOf, useAuth } from "@loop/auth";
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
import { MyBusinessPage } from "./MyBusinessPage";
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

// Ads ops (the ads role) get the operations pages; every other signed-in
// account gets advertiser self-service (ADR 0044).
function Home() {
  const { user } = useAuth();
  if (!rolesOf(user).includes("ads")) return <MyBusinessPage />;
  return (
    <AdsDataProvider>
      <Routes />
    </AdsDataProvider>
  );
}

// No StrictMode: the OIDC code callback must be handled exactly once.
createRoot(document.getElementById("root")!).render(
  <PortalAuth config={config}>
    <ApiProvider baseUrl={config.apiBaseUrl}>
      <Home />
    </ApiProvider>
  </PortalAuth>,
);
