import { Fragment } from "react";
import { usePref } from "../lib/prefs";
import { preview } from "../lib/preview";
import { color } from "../lib/theme";
import { Group, Row, SectionLabel } from "./kit";
import type { IconName } from "./ui";

// Grouped settings rows (screens 22 and G4 to G7). A row either opens
// something (go), switches or cycles a server setting (bind, choice; see
// lib/settings), or switches or cycles a value kept on this device
// (toggle, options). "sample" values are design sample text shown only in
// test builds.
export interface SettingRow {
  i: IconName;
  n: string;
  sub?: string;
  sample?: string;
  value?: string;
  toggle?: boolean;
  options?: string[];
  go?: () => void;
  danger?: boolean;
  /** A server setting switch. */
  bind?: { on: boolean; set: (v: boolean) => void };
  /** A server setting with choices, as [value, label] in cycling order. */
  choice?: { value: string; options: [string, string][]; set: (v: string) => void };
  /** Shown instead of acting, e.g. when a parent set this. */
  locked?: string;
}
export interface SettingGroup {
  h?: string;
  rows: SettingRow[];
}

export function SettingsList({ id, groups }: { id: string; groups: SettingGroup[] }) {
  return (
    <>
      {groups.map((g, gi) => (
        <Fragment key={g.h ?? gi}>
          {g.h ? <SectionLabel>{g.h}</SectionLabel> : null}
          <Group>
            {g.rows.map((r, i) => (
              <SettingItem key={r.n} id={`${id}.${r.n}`} row={r} last={i === g.rows.length - 1} />
            ))}
          </Group>
        </Fragment>
      ))}
    </>
  );
}

function SettingItem({ id, row, last }: { id: string; row: SettingRow; last: boolean }) {
  const [on, setOn] = usePref<boolean>(id, row.toggle ?? false);
  const [opt, setOpt] = usePref<string>(id, row.options?.[0] ?? "");
  const tint = row.danger ? color.live : color.text;
  const value = row.options ? opt : (row.value ?? (preview ? row.sample : undefined));
  if (row.locked) return <Row icon={row.i} label={row.n} sub={row.locked} value={row.choice ? label(row.choice) : undefined} tint={tint} last={last} />;
  if (row.bind) return <Row icon={row.i} label={row.n} sub={row.sub} toggle={{ value: row.bind.on, onChange: row.bind.set }} last={last} />;
  if (row.choice) {
    const c = row.choice;
    const i = c.options.findIndex(([v]) => v === c.value);
    const next = c.options[(i + 1) % c.options.length]![0];
    return <Row icon={row.i} label={row.n} sub={row.sub} value={label(c)} onPress={() => c.set(next)} chevron tint={tint} last={last} />;
  }
  if (row.toggle !== undefined) return <Row icon={row.i} label={row.n} sub={row.sub} toggle={{ value: on, onChange: setOn }} last={last} />;
  const press = row.options ? () => setOpt(row.options![(row.options!.indexOf(opt) + 1) % row.options!.length]!) : row.go;
  return <Row icon={row.i} label={row.n} sub={row.sub} value={value} onPress={press} chevron={!!press} tint={tint} last={last} />;
}

function label(c: NonNullable<SettingRow["choice"]>): string {
  return c.options.find(([v]) => v === c.value)?.[1] ?? c.value;
}
