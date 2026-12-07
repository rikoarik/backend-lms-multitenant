import type { NextConfig } from "next";

const isDemo = process.env.LMS_DEMO === "1";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  // Allows an isolated verification build (e.g. NEXT_DIST_DIR=.next-final) to run beside a shared tree.
  distDir: process.env.NEXT_DIST_DIR ?? ".next",
  devIndicators: false,
  // Exposed as a public, non-secret build marker so the shell can render the demo label.
  // The runtime module itself is selected by tools/select-runtime.mjs before each command.
  env: {
    NEXT_PUBLIC_LMS_DEMO: isDemo ? "1" : "0",
  },
};

export default nextConfig;
