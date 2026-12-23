import { Redirect, router } from "expo-router";
import { useEffect, useRef, useState } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { CountryCodeButton } from "../components/CountryCodePicker";
import { Header, IconButton, PreviewTag, Tabs, goBack } from "../components/kit";
import { Button, Notice, Screen } from "../components/ui";
import { useAuth } from "../lib/auth";
import { DEFAULT_COUNTRY, country, splitInternational, toE164 } from "../lib/countries";
import { useCreatePhoneAccount, useSendCode } from "../lib/phoneSignup";
import { preview } from "../lib/preview";
import { color, font, radius } from "../lib/theme";

// Screen 02 Sign up. Email sign-up opens Keycloak's registration form with
// the address filled in; Keycloak verifies the address. Phone sign-up
// (ADR 0052): Loop texts a 6-digit code, the person types it with their
// name and a password, Loop creates the account (username = the number)
// and the sign-in page opens with the number filled in. Offline preview
// builds keep the design's code step without a server.
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/;
const TABS = ["Phone", "Email"] as const;

export default function SignUp() {
  const { signedIn, signIn, ready, error } = useAuth();
  const insets = useSafeAreaInsets();
  const [tab, setTab] = useState<(typeof TABS)[number]>("Email");
  const [email, setEmail] = useState("");
  const [phone, setPhone] = useState("");
  const [iso, setIso] = useState(DEFAULT_COUNTRY);
  const [codeStep, setCodeStep] = useState(false);
  const [sending, setSending] = useState(false);
  const [phoneError, setPhoneError] = useState<string | null>(null);
  const sendCode = useSendCode();
  if (signedIn) return <Redirect href="/interests" />;

  const emailOk = EMAIL.test(email.trim());
  // E.164 number (+2519...) the SMS step will send once a provider exists.
  const e164 = toE164(iso, phone);
  const phoneOk = e164 !== null && phone.replace(/\D/g, "").length >= 6;
  const typePhone = (t: string) => {
    const split = splitInternational(t, iso);
    if (split) {
      setIso(split.iso);
      setPhone(split.national);
    } else setPhone(t.replace(/[^\d ()+-]/g, ""));
  };
  const next = () => {
    if (tab === "Email" && emailOk) void signIn({ register: true, loginHint: email.trim() });
    if (tab === "Phone" && phoneOk && e164) {
      if (preview) return setCodeStep(true);
      setSending(true);
      setPhoneError(null);
      void sendCode(e164).then((err) => {
        setSending(false);
        if (err) setPhoneError(err);
        else setCodeStep(true);
      });
    }
  };

  return (
    <Screen>
      <Header back onBack={() => (codeStep ? setCodeStep(false) : goBack("/"))} right={<IconButton icon="help-outline" label="Help" onPress={() => router.push("/help")} />} />
      <View style={styles.body}>
        <Text style={styles.h1} accessibilityRole="header">
          Sign up
        </Text>
        <Tabs tabs={TABS} value={tab} onChange={(t) => { setTab(t); setCodeStep(false); }} stretch />
        {tab === "Email" ? (
          <TextInput
            style={styles.field}
            value={email}
            onChangeText={setEmail}
            placeholder="Email address"
            placeholderTextColor={color.muted}
            accessibilityLabel="Email address"
            autoCapitalize="none"
            autoCorrect={false}
            keyboardType="email-address"
            autoComplete="email"
            maxLength={254}
            onSubmitEditing={next}
          />
        ) : (
          <>
            <View style={styles.phoneRow}>
              <CountryCodeButton iso={iso} onChange={(next) => { setIso(next); setCodeStep(false); }} />
              <TextInput
                style={[styles.field, { flex: 1, borderTopLeftRadius: 0, borderBottomLeftRadius: 0 }]}
                value={phone}
                onChangeText={typePhone}
                placeholder={country(iso).example ?? "Phone number"}
                placeholderTextColor={color.muted}
                accessibilityLabel="Phone number"
                keyboardType="phone-pad"
                autoComplete="tel"
                maxLength={20}
              />
            </View>
            {codeStep && e164 ? (
              <CodeStep to={e164} onResend={() => sendCode(e164)} onCreated={() => void signIn({ loginHint: e164 })} />
            ) : null}
            {phoneError ? <Notice title="Could not send the code" detail={phoneError} /> : null}
          </>
        )}
        {error ? <Notice title="Could not open sign-up" detail={error} /> : null}
      </View>
      <View style={[styles.footer, { paddingBottom: Math.max(insets.bottom, 16) }]}>
        <Text style={styles.legal}>By continuing, you agree to Loop’s Terms of Service and confirm you’ve read the Privacy Policy.</Text>
        <Button
          label="Next"
          onPress={next}
          disabled={!ready || (tab === "Email" ? !emailOk : !phoneOk || codeStep || sending)}
          variant={(tab === "Email" ? emailOk : phoneOk && !codeStep && !sending) ? "primary" : "secondary"}
        />
      </View>
    </Screen>
  );
}

function CodeStep({ to, onResend, onCreated }: { to: string; onResend: () => Promise<string | null>; onCreated: () => void }) {
  const [code, setCode] = useState("");
  const [left, setLeft] = useState(42);
  const [firstName, setFirstName] = useState("");
  const [lastName, setLastName] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const create = useCreatePhoneAccount();
  const input = useRef<React.ComponentRef<typeof TextInput>>(null);
  useEffect(() => {
    const t = setInterval(() => setLeft((s) => Math.max(0, s - 1)), 1000);
    return () => clearInterval(t);
  }, []);
  const ok = code.length === 6 && firstName.trim() !== "" && lastName.trim() !== "" && password.length >= 8;
  const submit = async () => {
    if (!ok || busy) return;
    if (preview) return setErr("This preview build has no server, so no account is created.");
    setBusy(true);
    setErr(null);
    const e = await create({ phone: to, code, password, firstName, lastName });
    setBusy(false);
    if (e) setErr(e);
    else onCreated();
  };
  return (
    <View style={{ gap: 12 }}>
      <View style={{ flexDirection: "row", alignItems: "center", gap: 8 }}>
        <Text style={styles.hint}>We sent a 6-digit code to {to}.</Text>
        {preview ? <PreviewTag /> : null}
      </View>
      <Pressable style={styles.boxes} onPress={() => input.current?.focus()} accessibilityLabel="Verification code">
        {Array.from({ length: 6 }, (_, i) => {
          const active = i === code.length;
          return (
            <View key={i} style={[styles.box, active && styles.boxOn]}>
              <Text style={styles.boxText}>{code[i] ?? (active ? "|" : "")}</Text>
            </View>
          );
        })}
      </Pressable>
      <TextInput
        ref={input}
        value={code}
        onChangeText={(t) => setCode(t.replace(/\D/g, "").slice(0, 6))}
        keyboardType="number-pad"
        autoComplete="one-time-code"
        textContentType="oneTimeCode"
        accessibilityLabel="Verification code"
        style={styles.hidden}
        autoFocus
      />
      <Text style={styles.hint}>
        {left > 0 ? (
          <>
            Resend code in <Text style={{ fontFamily: font.uiBold, color: color.text }}>0:{String(left).padStart(2, "0")}</Text>
          </>
        ) : (
          <Text
            style={{ fontFamily: font.uiBold, color: color.text }}
            onPress={() => {
              setLeft(42);
              if (!preview) void onResend().then((e) => setErr(e));
            }}
          >
            Resend code
          </Text>
        )}
      </Text>
      <View style={{ flexDirection: "row", gap: 8 }}>
        <TextInput style={[styles.field, { flex: 1 }]} value={firstName} onChangeText={setFirstName} placeholder="First name" placeholderTextColor={color.muted} accessibilityLabel="First name" autoComplete="given-name" maxLength={100} />
        <TextInput style={[styles.field, { flex: 1 }]} value={lastName} onChangeText={setLastName} placeholder="Last name" placeholderTextColor={color.muted} accessibilityLabel="Last name" autoComplete="family-name" maxLength={100} />
      </View>
      <TextInput
        style={styles.field}
        value={password}
        onChangeText={setPassword}
        placeholder="Password (8 or more characters)"
        placeholderTextColor={color.muted}
        accessibilityLabel="Password"
        secureTextEntry
        autoComplete="new-password"
        maxLength={128}
        onSubmitEditing={() => void submit()}
      />
      {err ? <Notice title="Could not create your account" detail={err} /> : null}
      <Button label={busy ? "Creating account…" : "Create account"} onPress={() => void submit()} disabled={!ok || busy} variant={ok && !busy ? "primary" : "secondary"} />
    </View>
  );
}

const styles = StyleSheet.create({
  body: { flex: 1, paddingHorizontal: 24, gap: 18 },
  h1: { fontFamily: font.display, fontSize: 28, color: color.text, marginTop: 8 },
  field: { minHeight: 52, backgroundColor: color.surface3, borderRadius: radius.md, paddingHorizontal: 14, color: color.text, fontFamily: font.ui, fontSize: 16 },
  phoneRow: { flexDirection: "row", alignItems: "stretch" },
  hint: { fontFamily: font.ui, fontSize: 12, color: color.muted },
  boxes: { flexDirection: "row", gap: 8 },
  box: { flex: 1, aspectRatio: 0.9, maxWidth: 56, borderRadius: radius.md, backgroundColor: color.surface3, alignItems: "center", justifyContent: "center", borderWidth: 2, borderColor: "transparent" },
  boxOn: { borderColor: color.accent },
  boxText: { fontFamily: font.uiBold, fontSize: 22, color: color.text },
  hidden: { position: "absolute", opacity: 0, height: 1, width: 1 },
  footer: { paddingHorizontal: 24, gap: 14 },
  legal: { fontFamily: font.ui, fontSize: 11, lineHeight: 16, color: color.muted },
});
