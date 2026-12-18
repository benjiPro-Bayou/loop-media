import { loadPortalConfig, PortalAuth } from "@loop/auth/portal";
import "@loop/ui/styles.css";
import "@loop/ui/ops.css";
import "./admin.css";
import { navigate, useLocation } from "@loop/ui/ops";
import { useEffect } from "react";
import { createRoot } from "react-dom/client";
import { ApiProvider } from "./api";
import { AppealsPage } from "./AppealsPage";
import { AuditPage } from "./AuditPage";
import { CasePage } from "./CasePage";
import { ConnectorsPage } from "./ConnectorsPage";
import { ContentPage } from "./ContentPage";
import { LivePage } from "./LivePage";
import { DeadLettersPage } from "./DeadLettersPage";
import { LogsPage } from "./LogsPage";
import { OverviewPage } from "./OverviewPage";
import { ReportsPage } from "./ReportsPage";
import { RolesPage } from "./RolesPage";
import { RulesPage } from "./RulesPage";
import { SafetyPage } from "./SafetyPage";
import { ShopPage } from "./ShopPage";
import { useRoles } from "./Shell";
import { UserPage } from "./UserPage";
import { UsersPage } from "./UsersPage";
import { applyWellness } from "./wellness";

applyWellness();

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
  const userId = /^\/users\/([0-9a-f-]{36})$/i.exec(path)?.[1];
  const page = (() => {
    if (moderator && path === "/") return <OverviewPage />;
    if (moderator && path === "/reports") return <ReportsPage />;
    if (moderator && path === "/appeals") return <AppealsPage />;
    if (moderator && path === "/safety") return <SafetyPage />;
    if (moderator && path === "/rules") return <RulesPage />;
    if (moderator && path === "/live") return <LivePage />;
    if (moderator && caseId) return <CasePage key={caseId} id={caseId} />;
    if (moderator && path === "/users") return <UsersPage />;
    if (moderator && userId) return <UserPage key={userId} id={userId} />;
    if (moderator && path === "/content") return <ContentPage />;
    if (moderator && path === "/shop") return <ShopPage />;
    if (admin && path === "/audit") return <AuditPage />;
    if (admin && path === "/logs") return <LogsPage />;
    if (admin && path === "/dead-letters") return <DeadLettersPage />;
    if (admin && path === "/connectors") return <ConnectorsPage />;
    if (admin && path === "/roles") return <RolesPage />;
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
