// Serves the web export (dist/) on :8081 with a single-page fallback, for
// local checks, the Playwright tests and ./loop. Development use only.
import { createReadStream, statSync } from "node:fs";
import { createServer } from "node:http";
import { extname, join, normalize } from "node:path";

const root = join(import.meta.dirname, "..", "dist");
const port = Number(process.env.PORT ?? 8081);
// 127.0.0.1 unless a container publishes the port (Dockerfile.phone-web).
const host = process.env.HOST ?? "127.0.0.1";
const types = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".png": "image/png", ".ico": "image/x-icon", ".ttf": "font/ttf", ".json": "application/json" };

createServer((req, res) => {
  const url = new URL(req.url ?? "/", "http://localhost");
  let file = normalize(join(root, decodeURIComponent(url.pathname)));
  if (!file.startsWith(root)) return res.writeHead(400).end();
  try {
    if (!statSync(file).isFile()) throw new Error();
  } catch {
    file = join(root, "index.html");
  }
  res.writeHead(200, { "Content-Type": types[extname(file)] ?? "application/octet-stream", "X-Content-Type-Options": "nosniff" });
  createReadStream(file).pipe(res);
}).listen(port, host, () => console.log(`serving ${root} on http://localhost:${port}`));
