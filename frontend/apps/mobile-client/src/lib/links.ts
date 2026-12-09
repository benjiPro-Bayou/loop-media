// Public web links for sharing. The web client runs on its own origin; a
// build can set EXPO_PUBLIC_WEB_BASE_URL. Without it the development
// convention applies: the gateway on :8080 and the web client on :3000.
export function webBase(origin: string): string {
  const set = process.env.EXPO_PUBLIC_WEB_BASE_URL;
  if (set) return set.replace(/\/+$/, "");
  return origin.replace(/:8080$/, ":3000");
}

export function videoLink(origin: string, id: string): string {
  return `${webBase(origin)}/v/${encodeURIComponent(id)}`;
}
