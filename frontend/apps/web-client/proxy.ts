import { NextResponse, type NextRequest } from "next/server";

// A fresh nonce per request for Next's own inline scripts; nothing else may
// run. API, sign-in and upload hosts are the only places the page talks to.
export function proxy(req: NextRequest) {
  const nonce = btoa(crypto.randomUUID());
  const api = new URL(process.env.NEXT_PUBLIC_LOOP_API_URL ?? "http://localhost:8080/v1").origin;
  const uploads = process.env.LOOP_UPLOAD_ORIGIN ?? "http://localhost:9000";
  // Published HLS playlists, segments and thumbnails (gateway /media/videos/).
  const media = process.env.LOOP_MEDIA_ORIGIN ?? "http://localhost:8080";
  const dev = process.env.NODE_ENV === "development";
  const csp = [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${dev ? " 'unsafe-eval'" : ""}`,
    `style-src 'self'${dev ? " 'unsafe-inline'" : ""}`,
    // Inline style attributes only (no inline <style> or script).
    "style-src-attr 'unsafe-inline'",
    "font-src 'self'",
    `img-src 'self' data: blob: ${media}`,
    `media-src 'self' blob: ${uploads} ${media}`,
    `connect-src 'self' ${api} ${uploads} ${media}`,
    "frame-ancestors 'none'",
    "base-uri 'none'",
    `form-action 'self' ${api}`,
    "object-src 'none'",
  ].join("; ");
  const headers = new Headers(req.headers);
  headers.set("x-nonce", nonce);
  headers.set("Content-Security-Policy", csp);
  const res = NextResponse.next({ request: { headers } });
  res.headers.set("Content-Security-Policy", csp);
  res.headers.set("X-Content-Type-Options", "nosniff");
  res.headers.set("Referrer-Policy", "strict-origin-when-cross-origin");
  res.headers.set("Permissions-Policy", "camera=(), microphone=(), geolocation=()");
  res.headers.set("Cross-Origin-Opener-Policy", "same-origin");
  return res;
}

export const config = {
  matcher: [{ source: "/((?!_next/static|_next/image|favicon.ico).*)" }],
};
