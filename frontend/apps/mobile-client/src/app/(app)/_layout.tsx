import { Redirect, Stack } from "expo-router";
import { ClosedAccount } from "../../components/ClosedAccount";
import { LimitReached } from "../../components/LimitReached";
import { useApi } from "../../lib/api";
import { useAuth } from "../../lib/auth";
import { useScreenTimeReporter } from "../../lib/screenTime";
import { color } from "../../lib/theme";

// Every screen in this group needs a signed-in user.
export default function SignedInLayout() {
  const { signedIn } = useAuth();
  if (!signedIn) return <Redirect href="/" />;
  return <Open />;
}

function Open() {
  const { me } = useApi();
  return me?.closure ? <ClosedAccount me={me} closure={me.closure} /> : <SignedIn />;
}

function SignedIn() {
  useScreenTimeReporter();
  return (
    <>
    <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: color.bg }, animation: "fade" }}>
      <Stack.Screen name="post" options={{ animation: "slide_from_bottom" }} />
      <Stack.Screen name="camera" options={{ animation: "slide_from_bottom" }} />
      <Stack.Screen name="go-live" options={{ animation: "slide_from_bottom" }} />
      <Stack.Screen name="duet" options={{ animation: "slide_from_bottom" }} />
    </Stack>
    <LimitReached />
    </>
  );
}
