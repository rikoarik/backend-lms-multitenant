export function resolveLiveDemoUrl(value: string | undefined, isDemoBuild: boolean): string | null {
  if (isDemoBuild || !value) return null;

  try {
    const url = new URL(value);
    if (url.protocol !== "https:" || url.username || url.password || /[?#]/.test(url.href)) return null;
    const hostname = url.hostname.replace(/\.$/, "");
    if (!hostname.includes(".") || /^\d+(?:\.\d+){3}$/.test(hostname) || /\.(?:localhost|local|internal|test|invalid|example)$/.test(hostname)) {
      return null;
    }
    return url.href;
  } catch {
    return null;
  }
}

export function getLiveDemoUrl() {
  return resolveLiveDemoUrl(
    process.env.LMS_LIVE_DEMO_URL,
    process.env.NEXT_PUBLIC_LMS_DEMO === "1" || process.env.LMS_DEMO === "1",
  );
}
