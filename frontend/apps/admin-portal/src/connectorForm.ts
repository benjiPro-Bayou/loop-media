// Client-side checks for a draft connector version. They mirror the API
// contract (ConnectorVersionRequest) to give early feedback; core-api
// validates again and is the authority.
export interface Pair {
  key: string;
  value: string;
}

export interface DraftInput {
  baseUrl: string;
  settings: Pair[];
  secretRefs: Pair[];
}

export interface DraftBody {
  base_url: string;
  settings: Record<string, string | number | boolean>;
  secret_refs: Record<string, string>;
}

export const VAULT_REF = /^vault:[a-z0-9/_-]+#[a-z0-9_]+$/;
const SECRET_LIKE = /(secret|password|passwd|token|api[_-]?key|private[_-]?key|credential)/i;
const KEY = /^[A-Za-z0-9_.-]{1,64}$/;

/** Settings values: true/false and plain numbers become JSON booleans and numbers. */
function settingValue(v: string): string | number | boolean {
  const t = v.trim();
  if (t === "true") return true;
  if (t === "false") return false;
  if (/^-?\d+(\.\d+)?$/.test(t) && Number.isFinite(Number(t))) return Number(t);
  return v;
}

export function buildDraft(input: DraftInput): { body?: DraftBody; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  const url = input.baseUrl.trim();
  try {
    const u = new URL(url);
    if (u.protocol !== "https:") errors.base_url = "Use an https:// URL.";
  } catch {
    errors.base_url = "Enter a full https:// URL.";
  }
  if (url.length > 2048) errors.base_url = "URL is too long.";

  const settings: DraftBody["settings"] = {};
  input.settings.forEach((p, i) => {
    if (!p.key.trim() && !p.value.trim()) return;
    if (!KEY.test(p.key.trim())) errors[`settings.${i}`] = "Keys use letters, digits, dot, dash or underscore.";
    else if (SECRET_LIKE.test(p.key)) errors[`settings.${i}`] = "This looks like a secret. Put it in Vault and add a secret reference instead.";
    else if (p.value.length > 1024) errors[`settings.${i}`] = "Value is too long.";
    else settings[p.key.trim()] = settingValue(p.value);
  });
  if (Object.keys(settings).length > 50) errors.settings = "At most 50 settings.";

  const secretRefs: DraftBody["secret_refs"] = {};
  input.secretRefs.forEach((p, i) => {
    if (!p.key.trim() && !p.value.trim()) return;
    if (!KEY.test(p.key.trim())) errors[`secret_refs.${i}`] = "Names use letters, digits, dot, dash or underscore.";
    else if (!VAULT_REF.test(p.value.trim())) errors[`secret_refs.${i}`] = "Use a Vault reference: vault:<path>#<key>.";
    else secretRefs[p.key.trim()] = p.value.trim();
  });
  if (Object.keys(secretRefs).length > 20) errors.secret_refs = "At most 20 secret references.";

  if (Object.keys(errors).length) return { errors };
  return { body: { base_url: url, settings, secret_refs: secretRefs }, errors };
}
