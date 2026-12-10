import { loadPortalConfig, PortalAuth } from "@loop/auth/portal";
import "@loop/ui/styles.css";
import "@loop/ui/ops.css";
import "./admin.css";
import { navigate, useLocation } from "@loop/ui/ops";
import { useEffect } from "react";
import { createRoot } from "react-dom/client";
import { ApiProvider } from "./api";
import { AuditPage } from "./AuditPage";
import { CasePage } from "./CasePage";
import { ConnectorsPage } from "./ConnectorsPage";
import { LivePage } from "./LivePage";
import { OverviewPage } from "./OverviewPage";
import { ReportsPage } from "./ReportsPage";
import { useRoles } from "./Shell";

const config = await loadPortalConfig({
  apiBaseUrl: "http://localhost:8080/v1",
  oidcAuthority: "http://localhost:8080/auth/realms/loop",
  oidcClientId: "admin-portal",
});

function Routes() {
  const { path } = useLocation();
  const { moderator, admin } = useRoles();
  const home = moderator ? "/" : "/connectors";
  const caseId = /^\/reports\/([0-9a-f-]{36})$/i.exec(path)?.[1];
  const page = (() => {
    if (moderator && path === "/") return <OverviewPage />;
    if (moderator && path === "/reports") return <ReportsPage />;
    if (moderator && path === "/live") return <LivePage />;
    if (moderator && caseId) return <CasePage key={caseId} id={caseId} />;
    if (admin && path === "/audit") return <AuditPage />;
    if (admin && path === "/connectors") return <ConnectorsPage />;
    return null;
  })();
  useEffect(() => {
    if (!page) navigate(home);
  }, [page, home]);
  return page;
}

// No StrictMode: the OIDC code callback must be handled exactly once.
createRoot(document.getElementById("root")!).render(
  <PortalAuth config={config} role={["admin", "moderator"]}>
    <ApiProvider baseUrl={config.apiBaseUrl}>
      <Routes />
    </ApiProvider>
  </PortalAuth>,
);
