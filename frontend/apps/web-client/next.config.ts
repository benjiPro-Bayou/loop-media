import type { NextConfig } from "next";

const config: NextConfig = {
  output: "standalone",
  poweredByHeader: false,
  reactStrictMode: true,
  transpilePackages: ["@loop/api-client", "@loop/auth", "@loop/ui"],
  // The workspace root, so the standalone output includes the packages.
  outputFileTracingRoot: new URL("../..", import.meta.url).pathname,
};

export default config;
