import { BricolageGrotesque_700Bold } from "@expo-google-fonts/bricolage-grotesque";
import { InstrumentSans_400Regular, InstrumentSans_500Medium, InstrumentSans_700Bold } from "@expo-google-fonts/instrument-sans";
import { useFonts } from "expo-font";
import { Stack } from "expo-router";
import { StatusBar } from "expo-status-bar";
import { View } from "react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";
import { ApiProvider } from "../lib/api";
import { AuthProvider } from "../lib/auth";
import { RealtimeProvider } from "../lib/realtime";
import { ServerProvider } from "../lib/server";
import { color } from "../lib/theme";

export default function RootLayout() {
  const [fontsLoaded] = useFonts({ BricolageGrotesque_700Bold, InstrumentSans_400Regular, InstrumentSans_500Medium, InstrumentSans_700Bold });
  if (!fontsLoaded) return <View style={{ flex: 1, backgroundColor: color.bg }} />;
  return (
    <SafeAreaProvider>
      <ServerProvider>
        <AuthProvider>
          <ApiProvider>
            <RealtimeProvider>
              <StatusBar style="light" />
              {/* Phones use the full screen. Tablets and desktop browsers show
                  the app as a centred phone-width column, like the design. */}
              <View style={{ flex: 1, backgroundColor: color.bg }}>
                <View style={{ flex: 1, width: "100%", maxWidth: 520, alignSelf: "center" }}>
                  <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: color.bg }, animation: "fade" }} />
                </View>
              </View>
            </RealtimeProvider>
          </ApiProvider>
        </AuthProvider>
      </ServerProvider>
    </SafeAreaProvider>
  );
}
