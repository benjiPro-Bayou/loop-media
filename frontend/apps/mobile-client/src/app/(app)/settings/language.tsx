import { Text } from "react-native";
import { Group, Header, Page, Row, SectionLabel } from "../../../components/kit";
import { Screen } from "../../../components/ui";
import { APP_LANGUAGES, useLanguage, VIDEO_LANGUAGES } from "../../../lib/i18n";
import { useSettings } from "../../../lib/settings";
import { color, font } from "../../../lib/theme";

// Language (ADR 0056): the app's own language, kept on this phone, and the
// video languages For You prefers, kept on the server.
export default function Language() {
  const { lang, setLang, t } = useLanguage();
  const { settings, update } = useSettings();
  const chosen = settings.content.languages ?? [];
  const toggle = (code: (typeof VIDEO_LANGUAGES)[number]["code"], on: boolean) =>
    update((s) => {
      const now = (s.content.languages ?? []).filter((c) => c !== code);
      s.content.languages = on ? [...now, code] : now;
    });
  return (
    <Screen>
      <Header title={t("language.title")} />
      <Page>
        <SectionLabel>{t("language.app")}</SectionLabel>
        <Group>
          {APP_LANGUAGES.map((l, i) => (
            <Row key={l.code} label={l.name} value={lang === l.code ? "✓" : undefined} onPress={() => setLang(l.code)} last={i === APP_LANGUAGES.length - 1} />
          ))}
        </Group>
        <Text style={{ fontFamily: font.ui, fontSize: 12, color: color.muted }}>{t("language.appSub")}</Text>
        <SectionLabel>{t("language.videos")}</SectionLabel>
        <Group>
          {VIDEO_LANGUAGES.map((l, i) => (
            <Row
              key={l.code}
              label={l.name}
              sub={l.name === l.english ? undefined : l.english}
              toggle={{ value: chosen.includes(l.code), onChange: (on) => toggle(l.code, on) }}
              last={i === VIDEO_LANGUAGES.length - 1}
            />
          ))}
        </Group>
        <Text style={{ fontFamily: font.ui, fontSize: 12, color: color.muted }}>
          {chosen.length ? t("language.videosSub") : t("language.videosDefault")}
        </Text>
      </Page>
    </Screen>
  );
}
