import { useEffect, useRef, useState } from "react";
import { PanResponder, StyleSheet, Text, View, type LayoutRectangle } from "react-native";
import { STICKERS, showsAt, type Edit } from "../lib/edit";
import { font } from "../lib/theme";

// Preview of the edit's text, stickers and captions over the clip (ADR
// 0046), placed like the media worker places them: x and y are the centre
// as fractions of the frame, sizes are fractions of its height. Text and
// stickers can be dragged; captions follow a clock that loops with them.
function Draggable({ x, y, frame, onMove, children, label }: { x: number; y: number; frame: LayoutRectangle; onMove: (x: number, y: number) => void; children: React.ReactNode; label: string }) {
  const start = useRef({ x, y });
  const [pos, setPos] = useState({ x, y });
  useEffect(() => setPos({ x, y }), [x, y]);
  const pan = useRef(
    PanResponder.create({
      onStartShouldSetPanResponder: () => true,
      onPanResponderGrant: () => {
        start.current = { ...posRef.current };
      },
      onPanResponderMove: (_, g) => {
        const nx = Math.min(1, Math.max(0, start.current.x + g.dx / Math.max(frameRef.current.width, 1)));
        const ny = Math.min(1, Math.max(0, start.current.y + g.dy / Math.max(frameRef.current.height, 1)));
        posRef.current = { x: nx, y: ny };
        setPos({ x: nx, y: ny });
      },
      onPanResponderRelease: () => onMoveRef.current(posRef.current.x, posRef.current.y),
    }),
  ).current;
  const posRef = useRef(pos);
  posRef.current = pos;
  const frameRef = useRef(frame);
  frameRef.current = frame;
  const onMoveRef = useRef(onMove);
  onMoveRef.current = onMove;
  return (
    <View
      {...pan.panHandlers}
      accessibilityLabel={label}
      accessibilityHint="Drag to move"
      style={[styles.item, { left: pos.x * frame.width, top: pos.y * frame.height }]}
    >
      <View style={styles.centre}>{children}</View>
    </View>
  );
}

export function EditOverlay({ edit, onChange }: { edit: Edit; onChange?: (e: Edit) => void }) {
  const [frame, setFrame] = useState<LayoutRectangle>({ x: 0, y: 0, width: 0, height: 0 });
  const [t, setT] = useState(0);
  const loop = Math.max(0, ...(edit.captions ?? []).map((c) => c.end_ms), ...(edit.texts ?? []).map((x) => x.end_ms ?? 0)) + 500;
  useEffect(() => {
    if (loop <= 500) return;
    const t0 = Date.now();
    const id = setInterval(() => setT((Date.now() - t0) % loop), 100);
    return () => clearInterval(id);
  }, [loop]);
  const H = frame.height;
  const caption = (edit.captions ?? []).find((c) => showsAt(c, t));
  return (
    <View style={StyleSheet.absoluteFill} pointerEvents="box-none" onLayout={(e) => setFrame(e.nativeEvent.layout)}>
      {H > 0
        ? (edit.texts ?? []).map((x, i) =>
            showsAt(x, t) ? (
              <Draggable
                key={`t${i}`}
                x={x.x}
                y={x.y}
                frame={frame}
                label={`Text: ${x.text}`}
                onMove={(nx, ny) => onChange?.({ ...edit, texts: edit.texts!.map((o, j) => (j === i ? { ...o, x: nx, y: ny } : o)) })}
              >
                <Text
                  style={[
                    styles.text,
                    { fontSize: (x.size ?? 0.06) * H, color: x.color ?? "#FFFFFF" },
                    x.box ? styles.box : styles.shadow,
                  ]}
                >
                  {x.text}
                </Text>
              </Draggable>
            ) : null,
          )
        : null}
      {H > 0
        ? (edit.stickers ?? []).map((s, i) => {
            const st = STICKERS[s.kind];
            return (
              <Draggable
                key={`s${i}`}
                x={s.x}
                y={s.y}
                frame={frame}
                label={`Sticker: ${st.label}`}
                onMove={(nx, ny) => onChange?.({ ...edit, stickers: edit.stickers!.map((o, j) => (j === i ? { ...o, x: nx, y: ny } : o)) })}
              >
                <Text style={[styles.sticker, { fontSize: 0.045 * H * (s.scale ?? 1), color: st.fg, backgroundColor: st.bg }]}>{st.label}</Text>
              </Draggable>
            );
          })
        : null}
      {caption && H > 0 ? (
        <View style={[styles.caption, { top: H * 0.8 - 0.03 * H }]} pointerEvents="none">
          <Text style={[styles.captionText, { fontSize: 0.038 * H }]}>{caption.text}</Text>
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  item: { position: "absolute", width: 0, height: 0, overflow: "visible" },
  centre: { position: "absolute", transform: [{ translateX: "-50%" }, { translateY: "-50%" }], alignItems: "center", width: 320 },
  text: { fontFamily: font.uiBold, textAlign: "center" },
  box: { backgroundColor: "rgba(0,0,0,0.55)", paddingHorizontal: 8, paddingVertical: 2 },
  shadow: { textShadowColor: "rgba(0,0,0,0.6)", textShadowOffset: { width: 1, height: 1 }, textShadowRadius: 2 },
  sticker: { fontFamily: font.uiBold, paddingHorizontal: 10, paddingVertical: 4 },
  caption: { position: "absolute", left: 16, right: 16, alignItems: "center" },
  captionText: { fontFamily: font.uiBold, color: "#FFFFFF", backgroundColor: "rgba(0,0,0,0.6)", paddingHorizontal: 8, paddingVertical: 2, textAlign: "center" },
});
