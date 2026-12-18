import { Redirect, Stack } from "expo-router";
import { LimitReached } from "../../components/LimitReached";
import { useAuth } from "../../lib/auth";
import { useScreenTimeReporter } from "../../lib/screenTime";
import { color } from "../../lib/theme";

// Every screen in this group needs a signed-in user.
export default function SignedInLayout() {
  const { signedIn } = useAuth();
  if (!signedIn) return <Redirect href="/" />;
  return <SignedIn />;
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
