import { isPortError } from "@/lib/api/errors";
import { useT } from "@/lib/i18n/provider";

export function useIdentityError() {
  const t = useT();
  return (error: unknown, fallback: string) => {
    if (!isPortError(error)) return fallback;
    switch (error.code) {
      case "quota":
        return t("Too many requests. Wait a moment and try again.");
      case "unavailable":
        return t("This service is temporarily unavailable. Try again later.");
      case "offline":
        return t("Could not reach the service. Check your connection and try again.");
      default:
        return fallback;
    }
  };
}
