import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { STICKERS, TEXT_COLOURS, VOICES, type Edit, type StickerKind } from "../lib/edit";
import { color, font, radius } from "../lib/theme";
import { Chip, Sheet, SmallButton } from "./kit";
import { Button } from "./ui";

// The Edit screen's tool sheets (ADR 0046): Text, Stickers, Voice,
// Captions and Trim. Each changes the creation's edit; the overlay shows
// the result and the media worker bakes it in.
export type EditTool = "Text" | "Stickers" | "Voice" | "Captions" | "Trim";

const seconds = (ms: number | undefined) => `${((ms ?? 0) / 1000).toFixed(1)} s`;

function Stepper({ label, value, onChange, step = 500, min = 0, emptyLabel }: { label: string; value: number | undefined; onChange: (v: number | undefined) => void; step?: number; min?: number; emptyLabel?: string }) {
  return (
    <View style={styles.stepper}>
      <Text style={styles.label}>{label}</Text>
      <SmallButton label="" icon="remove" a11yLabel={`${label} earlier`} onPress={() => onChange(value === undefined ? undefined : Math.max(min, value - step) || (emptyLabel ? undefined : 0))} />
      <Text style={styles.value} accessibilityLabel={`${label}: ${value === undefined ? emptyLabel : seconds(value)}`}>
        {value === undefined ? emptyLabel : seconds(value)}
      </Text>
      <SmallButton label="" icon="add" a11yLabel={`${label} later`} onPress={() => onChange(Math.min(600_000, (value ?? 0) + step))} />
    </View>
  );
}

function TextSheet({ edit, onChange, onClose }: { edit: Edit; onChange: (e: Edit) => void; onClose: () => void }) {
  const [text, setText] = useState("");
  const [colour, setColour] = useState<string>("#FFFFFF");
  const [box, setBox] = useState(true);
  const texts = edit.texts ?? [];
  return (
    <>
      <TextInput
        style={styles.input}
        value={text}
        onChangeText={setText}
        maxLength={100}
        placeholder="Type something"
        placeholderTextColor={color.muted}
        accessibilityLabel="Text to add"
        autoFocus
      />
      <View style={styles.row}>
        {TEXT_COLOURS.map((c) => (
          <Pressable key={c} onPress={() => setColour(c)} accessibilityRole="button" accessibilityLabel={`Colour ${c}`} accessibilityState={{ selected: colour === c }} style={[styles.swatch, { backgroundColor: c }, colour === c && styles.swatchOn]} />
        ))}
        <Chip label="Box" selected={box} onPress={() => setBox(!box)} />
      </View>
      <Button
        label="Add text"
        disabled={!text.trim() || texts.length >= 10}
        onPress={() => {
          onChange({ ...edit, texts: [...texts, { text: text.trim(), x: 0.5, y: 0.35 + (texts.length % 4) * 0.1, color: colour, box }] });
          setText("");
          onClose();
        }}
      />
      {texts.map((t, i) => (
        <View key={i} style={styles.listRow}>
          <Text style={styles.listText} numberOfLines={1}>
            {t.text}
          </Text>
          <SmallButton label="" icon="delete" a11yLabel={`Remove ${t.text}`} onPress={() => onChange({ ...edit, texts: texts.filter((_, j) => j !== i) })} />
        </View>
      ))}
      <Text style={styles.hint}>Drag text on the video to move it.</Text>
    </>
  );
}

function StickerSheet({ edit, onChange, onClose }: { edit: Edit; onChange: (e: Edit) => void; onClose: () => void }) {
  const stickers = edit.stickers ?? [];
  return (
    <>
      <View style={styles.row}>
        {(Object.keys(STICKERS) as StickerKind[]).map((k) => (
          <Pressable
            key={k}
            accessibilityRole="button"
            accessibilityLabel={`Add ${STICKERS[k].label} sticker`}
            disabled={stickers.length >= 10}
            onPress={() => {
              onChange({ ...edit, stickers: [...stickers, { kind: k, x: 0.5, y: 0.2 + (stickers.length % 5) * 0.12 }] });
              onClose();
            }}
          >
            <Text style={[styles.sticker, { color: STICKERS[k].fg, backgroundColor: STICKERS[k].bg }]}>{STICKERS[k].label}</Text>
          </Pressable>
        ))}
      </View>
      {stickers.length ? <SmallButton label="Remove all stickers" icon="delete" onPress={() => onChange({ ...edit, stickers: [] })} /> : null}
      <Text style={styles.hint}>Drag stickers on the video to move them.</Text>
    </>
  );
}

function VoiceSheet({ edit, onChange }: { edit: Edit; onChange: (e: Edit) => void }) {
  return (
    <>
      <View style={styles.row}>
        <Chip label="None" selected={!edit.voice} onPress={() => onChange({ ...edit, voice: undefined })} />
        {VOICES.map((v) => (
          <Chip key={v.id} label={v.label} selected={edit.voice === v.id} onPress={() => onChange({ ...edit, voice: v.id })} />
        ))}
      </View>
      <Text style={styles.hint}>The effect changes your recorded voice. You hear it once the video is posted. A sound you picked replaces the recording instead.</Text>
    </>
  );
}

function CaptionSheet({ edit, onChange }: { edit: Edit; onChange: (e: Edit) => void }) {
  const caps = edit.captions ?? [];
  const [text, setText] = useState("");
  const lastEnd = caps.length ? caps[caps.length - 1]!.end_ms : 0;
  const set = (i: number, patch: Partial<(typeof caps)[number]>) => onChange({ ...edit, captions: caps.map((c, j) => (j === i ? { ...c, ...patch } : c)) });
  return (
    <>
      <View style={styles.listRow}>
        <TextInput
          style={[styles.input, { flex: 1 }]}
          value={text}
          onChangeText={setText}
          maxLength={120}
          placeholder="What is said next"
          placeholderTextColor={color.muted}
          accessibilityLabel="Caption text"
        />
        <SmallButton
          label="Add"
          tone="accent"
          onPress={() => {
            if (!text.trim() || caps.length >= 50) return;
            onChange({ ...edit, captions: [...caps, { text: text.trim(), start_ms: lastEnd, end_ms: lastEnd + 2000 }] });
            setText("");
          }}
        />
      </View>
      {caps.map((c, i) => (
        <View key={i} style={styles.capRow}>
          <View style={styles.listRow}>
            <Text style={styles.listText} numberOfLines={2}>
              {c.text}
            </Text>
            <SmallButton label="" icon="delete" a11yLabel={`Remove caption ${c.text}`} onPress={() => onChange({ ...edit, captions: caps.filter((_, j) => j !== i) })} />
          </View>
          <Stepper label="From" value={c.start_ms} onChange={(v) => set(i, { start_ms: v ?? 0, end_ms: Math.max(c.end_ms, (v ?? 0) + 500) })} />
          <Stepper label="To" value={c.end_ms} min={c.start_ms + 500} onChange={(v) => set(i, { end_ms: Math.max(v ?? 0, c.start_ms + 500) })} />
        </View>
      ))}
      <Text style={styles.hint}>Each caption follows the last one for 2 seconds; adjust the times to match what is said.</Text>
    </>
  );
}

function TrimSheet({ edit, onChange }: { edit: Edit; onChange: (e: Edit) => void }) {
  return (
    <>
      <Stepper label="Start" value={edit.trim_start_ms ?? 0} onChange={(v) => onChange({ ...edit, trim_start_ms: v || undefined })} />
      <Stepper label="End" value={edit.trim_end_ms} emptyLabel="End of clip" min={(edit.trim_start_ms ?? 0) + 500} onChange={(v) => onChange({ ...edit, trim_end_ms: v })} />
      <SmallButton label="Keep the whole clip" icon="restart-alt" onPress={() => onChange({ ...edit, trim_start_ms: undefined, trim_end_ms: undefined })} />
      <Text style={styles.hint}>Times are on the recording as it was made. The cut is applied when the video is processed.</Text>
    </>
  );
}

export function EditToolSheet({ tool, edit, onChange, onClose }: { tool: EditTool | null; edit: Edit; onChange: (e: Edit) => void; onClose: () => void }) {
  return (
    <Sheet visible={!!tool} onClose={onClose} title={tool ?? ""} height="auto">
      <ScrollView contentContainerStyle={styles.body} keyboardShouldPersistTaps="handled">
        {tool === "Text" ? <TextSheet edit={edit} onChange={onChange} onClose={onClose} /> : null}
        {tool === "Stickers" ? <StickerSheet edit={edit} onChange={onChange} onClose={onClose} /> : null}
        {tool === "Voice" ? <VoiceSheet edit={edit} onChange={onChange} /> : null}
        {tool === "Captions" ? <CaptionSheet edit={edit} onChange={onChange} /> : null}
        {tool === "Trim" ? <TrimSheet edit={edit} onChange={onChange} /> : null}
      </ScrollView>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  body: { padding: 16, gap: 14 },
  row: { flexDirection: "row", flexWrap: "wrap", gap: 8, alignItems: "center" },
  input: { backgroundColor: color.surface3, borderRadius: radius.md, color: color.text, fontFamily: font.ui, fontSize: 15, paddingHorizontal: 14, minHeight: 46 },
  swatch: { width: 32, height: 32, borderRadius: 16, borderWidth: 2, borderColor: color.line2 },
  swatchOn: { borderColor: color.accent, borderWidth: 3 },
  sticker: { fontFamily: font.uiBold, fontSize: 15, paddingHorizontal: 12, paddingVertical: 8, overflow: "hidden" },
  listRow: { flexDirection: "row", alignItems: "center", gap: 10 },
  listText: { flex: 1, fontFamily: font.uiMedium, fontSize: 14, color: color.text },
  capRow: { gap: 6, paddingVertical: 8, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: color.line2 },
  stepper: { flexDirection: "row", alignItems: "center", gap: 10 },
  label: { width: 50, fontFamily: font.uiMedium, fontSize: 14, color: color.text2 },
  value: { minWidth: 92, textAlign: "center", fontFamily: font.uiBold, fontSize: 14, color: color.text },
  hint: { fontFamily: font.ui, fontSize: 12, color: color.muted },
});
