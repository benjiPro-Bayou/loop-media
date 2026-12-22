import { useState } from "react";
import { useApi } from "../lib/api";
import { useAuth, type ActionStatus } from "../lib/auth";
import type { SettingRow } from "./SettingsList";
import { Notice } from "./ui";

/** The "Password" settings row (Account and Security) and what came of it. */
export function useChangePassword() {
  const { me } = useApi();
  const { changePassword } = useAuth();
  const [status, setStatus] = useState<ActionStatus | null>(null);
  const row: SettingRow = {
    i: "key",
    n: "Change password",
    sub: "Or set one if you signed up with your phone or Google",
    go: () => {
      setStatus(null);
      void changePassword(me?.handle).then(setStatus);
    },
  };
  const notice =
    status === "success" ? (
      <Notice tone="ok" title="Your password was changed" />
    ) : status === "error" ? (
      <Notice title="Your password was not changed" detail="Please try again, with the account you use in the app." />
    ) : null;
  return { row, notice };
}
