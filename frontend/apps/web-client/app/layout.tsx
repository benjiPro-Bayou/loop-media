import "@loop/ui/styles.css";
import "./web.css";
import type { Metadata } from "next";
import { headers } from "next/headers";
import type { ReactNode } from "react";
import { Providers } from "./providers";

export const metadata: Metadata = {
  title: "Loop",
  description: "Short videos from people worth watching.",
};

export default async function RootLayout({ children }: { children: ReactNode }) {
  // Reading the nonce makes every page render per request, so Next adds
  // the nonce to its scripts (see proxy.ts).
  await headers();
  return (
    <html lang="en">
      <body>
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
