import { Redirect } from "expo-router";

// Sign-in returns here. On web the popup is closed by
// WebBrowser.maybeCompleteAuthSession() in lib/auth.tsx; if the page was
// opened directly, go back to the start.
export default function AuthCallback() {
  return <Redirect href="/" />;
}
