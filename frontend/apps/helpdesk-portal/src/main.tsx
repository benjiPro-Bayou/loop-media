import { loadPortalConfig, PortalAuth } from "@loop/auth/portal";
import "@loop/ui/styles.css";
import "@loop/ui/ops.css";
import "./desk.css";
import { navigate, useLocation } from "@loop/ui/ops";
import { useEffect } from "react";
import { createRoot } from "react-dom/client";
import { ApiProvider } from "./api";
import { DeskPage } from "./DeskPage";

const config = await loadPortalConfig({
  apiBaseUrl: "http://localhost:8080/v1",
  oidcAuthority: "http://localhost:8080/auth/realms/loop",
  oidcClientId: "helpdesk-portal",
});

// "/" is the queue; "/tickets/<id>" opens a ticket next to it.
function Routes() {
  const { path } = useLocation();
  const id = /^\/tickets\/([0-9a-f-]{36})$/i.exec(path)?.[1] ?? null;
  const ok = path === "/" || id !== null;
  useEffect(() => {
    if (!ok) navigate("/");
  }, [ok]);
  return ok ? <DeskPage ticketId={id} /> : null;
}

// No StrictMode: the OIDC code callback must be handled exactly once.
createRoot(document.getElementById("root")!).render(
  <PortalAuth config={config} role="support">
    <ApiProvider baseUrl={config.apiBaseUrl}>
      <Routes />
    </ApiProvider>
  </PortalAuth>,
);
