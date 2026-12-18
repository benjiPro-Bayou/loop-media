import { unwrap } from "@loop/api-client";
import { useEffect, useState } from "react";
import { StyleSheet, Text, TextInput, View } from "react-native";
import { Header, Page, SectionLabel, goBack } from "../../../components/kit";
import { Button, Notice, Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { color, font, radius } from "../../../lib/theme";

// Edit profile (ADR 0041): name, an 80-character bio and one https link,
// all public. The safety filter may refuse words or blocked links.
export default function EditProfile() {
  const { api, me, setMe } = useApi();
  const [name, setName] = useState(me?.display_name ?? "");
  const [bio, setBio] = useState(me?.bio ?? "");
  const [link, setLink] = useState(me?.link ?? "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (!me) return;
    setName(me.display_name);
    setBio(me.bio ?? "");
    setLink(me.link ?? "");
  }, [me]);
  const save = async () => {
    setBusy(true);
    setError(null);
    try {
      const u = unwrap(await api.PATCH("/users/me", { body: { display_name: name.trim(), bio: bio.trim(), link: link.trim() } }));
      setMe(u);
      goBack("/me");
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Screen>
      <Header title="Edit profile" />
      <Page>
        <SectionLabel>Name</SectionLabel>
        <View style={styles.field}>
          <TextInput style={styles.input} value={name} onChangeText={setName} maxLength={30} accessibilityLabel="Name" placeholderTextColor={color.muted} />
        </View>
        <SectionLabel>Bio</SectionLabel>
        <View style={styles.field}>
          <TextInput
            style={[styles.input, { minHeight: 72, textAlignVertical: "top" }]}
            value={bio}
            onChangeText={setBio}
            maxLength={80}
            multiline
            placeholder="Tell people what you make"
            placeholderTextColor={color.muted}
            accessibilityLabel="Bio"
          />
        </View>
        <Text style={styles.count}>{bio.length}/80</Text>
        <SectionLabel>Link</SectionLabel>
        <View style={styles.field}>
          <TextInput
            style={styles.input}
            value={link}
            onChangeText={setLink}
            maxLength={200}
            autoCapitalize="none"
            autoCorrect={false}
            keyboardType="url"
            placeholder="yoursite.com"
            placeholderTextColor={color.muted}
            accessibilityLabel="Link"
          />
        </View>
        <Text style={styles.count}>Shown on your profile. Leave empty to remove it.</Text>
        {error ? <Notice title="Couldn’t save your profile" detail={error} /> : null}
        <Button label="Save" onPress={() => void save()} disabled={!name.trim()} busy={busy} />
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  field: { backgroundColor: color.surface2, borderRadius: radius.md, paddingHorizontal: 12 },
  input: { fontFamily: font.ui, fontSize: 15, color: color.text, paddingVertical: 12 },
  count: { fontFamily: font.ui, fontSize: 11, color: color.muted, marginTop: -8 },
});
