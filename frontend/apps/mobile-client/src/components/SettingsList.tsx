import { Fragment } from "react";
import { usePref } from "../lib/prefs";
import { preview } from "../lib/preview";
import { color } from "../lib/theme";
import { Group, Row, SectionLabel } from "./kit";
import type { IconName } from "./ui";

// Grouped settings rows (screens 22 and G4 to G7). A row either opens
// something (go), switches (toggle, kept on this device until the
// preferences API stores it), or cycles through options (options, also
// kept on this device). "sample" values are design sample text shown only
// in test builds.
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
  if (row.toggle !== undefined) return <Row icon={row.i} label={row.n} sub={row.sub} toggle={{ value: on, onChange: setOn }} last={last} />;
  const press = row.options ? () => setOpt(row.options![(row.options!.indexOf(opt) + 1) % row.options!.length]!) : row.go;
  return <Row icon={row.i} label={row.n} sub={row.sub} value={value} onPress={press} chevron={!!press} tint={tint} last={last} />;
}
