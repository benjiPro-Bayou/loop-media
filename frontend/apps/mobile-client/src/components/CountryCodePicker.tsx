import { useMemo, useState } from "react";
import { FlatList, Pressable, StyleSheet, Text, View } from "react-native";
import { country, flag, searchCountries, type Country } from "../lib/countries";
import { color, font, radius } from "../lib/theme";
import { Empty, SearchField, Sheet } from "./kit";
import { Icon } from "./ui";

/**
 * The calling-code button at the left of a phone field. Pressing it opens a
 * searchable sheet of every country (flag, name, +code); search by name,
 * ISO code or digits.
 */
export function CountryCodeButton({ iso, onChange }: { iso: string; onChange: (iso: string) => void }) {
  const [open, setOpen] = useState(false);
  const c = country(iso);
  return (
    <>
      <Pressable
        style={styles.button}
        onPress={() => setOpen(true)}
        accessibilityRole="button"
        accessibilityLabel={`Country code ${c.name} +${c.dial}`}
        accessibilityHint="Opens the list of countries"
        testID="country-code"
      >
        <Text style={styles.flag}>{flag(c.iso)}</Text>
        <Text style={styles.buttonText}>+{c.dial}</Text>
        <Icon name="expand-more" size={18} tint={color.muted} />
      </Pressable>
      {open ? (
        <CountrySheet
          selected={iso}
          onClose={() => setOpen(false)}
          onPick={(next) => {
            onChange(next);
            setOpen(false);
          }}
        />
      ) : null}
    </>
  );
}

function CountrySheet({ selected, onPick, onClose }: { selected: string; onPick: (iso: string) => void; onClose: () => void }) {
  const [q, setQ] = useState("");
  const list = useMemo(() => {
    const found = searchCountries(q);
    if (q.trim()) return found;
    // Selected country pinned on top of the full list.
    const sel = country(selected);
    return [sel, ...found.filter((c) => c.iso !== sel.iso)];
  }, [q, selected]);
  return (
    <Sheet visible onClose={onClose} title="Country code" height="85%">
      <View style={styles.searchWrap}>
        <SearchField value={q} onChange={setQ} placeholder="Search country or code" autoFocus />
      </View>
      <FlatList
        data={list}
        keyExtractor={(c) => c.iso}
        keyboardShouldPersistTaps="handled"
        initialNumToRender={20}
        renderItem={({ item }) => <CountryRow c={item} on={item.iso === selected} onPress={() => onPick(item.iso)} />}
        ListEmptyComponent={<Empty icon="search-off" title="No country found" detail="Try a country name or a code like 251." />}
      />
    </Sheet>
  );
}

function CountryRow({ c, on, onPress }: { c: Country; on: boolean; onPress: () => void }) {
  return (
    <Pressable
      style={({ pressed }) => [styles.row, pressed && { backgroundColor: color.surface3 }]}
      onPress={onPress}
      accessibilityRole="button"
      accessibilityLabel={`${c.name} +${c.dial}${on ? ", selected" : ""}`}
    >
      <Text style={styles.flag}>{flag(c.iso)}</Text>
      <Text style={styles.name} numberOfLines={1}>
        {c.name}
      </Text>
      <Text style={styles.dial}>+{c.dial}</Text>
      <View style={styles.check}>{on ? <Icon name="check" size={20} tint={color.accent} /> : null}</View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  button: {
    flexDirection: "row",
    alignItems: "center",
    gap: 6,
    minHeight: 52,
    backgroundColor: color.surface3,
    paddingHorizontal: 12,
    borderTopLeftRadius: radius.md,
    borderBottomLeftRadius: radius.md,
    borderRightWidth: 1,
    borderRightColor: color.line2,
  },
  buttonText: { fontFamily: font.uiBold, fontSize: 15, color: color.text },
  flag: { fontSize: 20 },
  searchWrap: { paddingHorizontal: 16, paddingBottom: 8 },
  row: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 52, paddingHorizontal: 20 },
  name: { flex: 1, fontFamily: font.ui, fontSize: 15, color: color.text },
  dial: { fontFamily: font.uiBold, fontSize: 14, color: color.muted },
  check: { width: 20 },
});
