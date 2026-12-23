import { unwrap, type Schemas } from "@loop/api-client";
import * as ImagePicker from "expo-image-picker";
import { useEffect, useState } from "react";
import { StyleSheet, Text, TextInput, View } from "react-native";
import { Header, Page, SectionLabel, SmallButton, goBack } from "../../../components/kit";
import { Avatar, Button, Notice, Screen } from "../../../components/ui";
import { useApi } from "../../../lib/api";
import { color, font, radius } from "../../../lib/theme";

// Edit profile: photo and username (ADR 0064), name, an 80-character bio
// and one https link (ADR 0041), all public. The safety filter may refuse
// words or blocked links. A photo is saved as soon as it is picked.
export default function EditProfile() {
  const { api, me, setMe } = useApi();
  const [handle, setHandle] = useState(me?.handle ?? "");
  const [photoBusy, setPhotoBusy] = useState(false);
  const [name, setName] = useState(me?.display_name ?? "");
  const [bio, setBio] = useState(me?.bio ?? "");
  const [link, setLink] = useState(me?.link ?? "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (!me) return;
    setHandle(me.handle);
    setName(me.display_name);
    setBio(me.bio ?? "");
    setLink(me.link ?? "");
    // A new photo must not undo what is typed, so only another person
    // fills the fields again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [me?.id]);
  const photo = async (change: () => Promise<Schemas["User"] | null>) => {
    setPhotoBusy(true);
    setError(null);
    try {
      const u = await change();
      if (u) setMe(u);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setPhotoBusy(false);
    }
  };
  const pick = () =>
    photo(async () => {
      const r = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ["images"], allowsEditing: true, aspect: [1, 1], quality: 0.8 });
      const a = r.canceled ? undefined : r.assets[0];
      if (!a) return null;
      const body = a.file ?? (await (await fetch(a.uri)).blob());
      return unwrap(
        await api.PUT("/users/me/photo", {
          body: body as unknown as string,
          bodySerializer: (b: unknown) => b as BodyInit,
          headers: { "Content-Type": a.mimeType ?? "image/jpeg" },
        }),
      );
    });
  const removePhoto = () =>
    photo(async () => {
      unwrap(await api.DELETE("/users/me/photo"));
      const { photo_url: _, ...rest } = me!;
      return rest;
    });
  const newHandle = handle.trim().replace(/^@/, "").toLowerCase();
  const save = async () => {
    setBusy(true);
    setError(null);
    try {
      const u = unwrap(await api.PATCH("/users/me", { body: { ...(newHandle && newHandle !== me?.handle ? { handle: newHandle } : {}), display_name: name.trim(), bio: bio.trim(), link: link.trim() } }));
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
        <View style={styles.photo}>
          <Avatar name={me?.display_name ?? "?"} src={me?.photo_url} size={88} />
          <View style={{ flexDirection: "row", gap: 8 }}>
            <SmallButton label={photoBusy ? "Saving…" : me?.photo_url ? "Change photo" : "Add photo"} tone="accent" onPress={photoBusy ? undefined : () => void pick()} />
            {me?.photo_url && !photoBusy ? <SmallButton label="Remove photo" onPress={() => void removePhoto()} /> : null}
          </View>
        </View>
        <SectionLabel>Username</SectionLabel>
        <View style={styles.field}>
          <TextInput style={styles.input} value={handle} onChangeText={setHandle} maxLength={30} autoCapitalize="none" autoCorrect={false} accessibilityLabel="Username" placeholderTextColor={color.muted} />
        </View>
        <Text style={styles.count}>You can change it once every 30 days. You still log in the same way as before.</Text>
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
        <Button label="Save" onPress={() => void save()} disabled={!name.trim() || newHandle.length < 3} busy={busy} />
      </Page>
    </Screen>
  );
}

const styles = StyleSheet.create({
  photo: { alignItems: "center", gap: 12, paddingVertical: 8 },
  field: { backgroundColor: color.surface2, borderRadius: radius.md, paddingHorizontal: 12 },
  input: { fontFamily: font.ui, fontSize: 15, color: color.text, paddingVertical: 12 },
  count: { fontFamily: font.ui, fontSize: 11, color: color.muted, marginTop: -8 },
});
