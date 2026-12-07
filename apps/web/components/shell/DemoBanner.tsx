"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { useApp } from "@/lib/api/context";
import type { Scenario } from "@/lib/api/types";
import Link from "next/link";
import { Icon } from "@/components/ui/icons";
import { useT } from "@/lib/i18n/provider";
import styles from "./shell.module.css";

const SCENARIOS: { value: Scenario; label: string }[] = [
  { value: "success", label: "Success" },
  { value: "loading", label: "Loading" },
  { value: "empty", label: "Empty" },
  { value: "error", label: "Error" },
  { value: "denied", label: "Permission denied" },
  { value: "timeout", label: "Timeout" },
  { value: "offline", label: "Offline" },
  { value: "quota", label: "Quota reached" },
  { value: "suspended", label: "Suspended" },
  { value: "pending", label: "Mutation pending" },
];

export function DemoBanner() {
  const t = useT();
  const { isDemo, ports, scenario, setScenario, switchIdentity, busy, session } = useApp();
  const router = useRouter();
  const [identities, setIdentities] = useState<{ id: string; name: string; persona: string }[]>([]);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!ports.demo) return;
    ports.demo
      .identities()
      .then(setIdentities)
      .catch(() => setError(t("Demo identities could not be loaded.")));
  }, [ports.demo, t]);

  if (!isDemo) return null;

  return (
    <div className={styles.banner} role="status" aria-label={t("Demo data notice")} data-demo-banner="true">
      <span className={styles.bannerLabel}>
        <Icon name="info" size={16} /> {t("Demo data: synthetic")}
      </span>
      <span className={styles.bannerText}>
        {error ??
          t("No payment, grade, certificate, identity check, AI answer or live media on this site is real. Scenarios only change presentation state.")}
      </span>
      <div className={styles.bannerControls}>
        <label className={styles.bannerControl}>
          {t("State")}
          <select
            className={styles.bannerSelect}
            value={scenario}
            onChange={(event) => setScenario(event.target.value as Scenario)}
            aria-label={t("Simulated response state")}
          >
            {SCENARIOS.map((item) => (
              <option key={item.value} value={item.value}>
                {t(item.label)}
              </option>
            ))}
          </select>
        </label>
        <label className={styles.bannerControl}>
          {t("Identity")}
          <select
            className={styles.bannerSelect}
            value={session?.user.id ?? ""}
            onChange={async (event) => {
              setError(null);
              try {
                const next = await switchIdentity(event.target.value);
                if (next.user.platformAccess) router.push("/platform/overview");
                else if (next.memberships[0]) {
                  router.push(
                    next.mode === "learn"
                      ? `/t/${next.memberships[0].slug}/learn`
                      : `/t/${next.memberships[0].slug}/overview`,
                  );
                } else router.push("/account/workspaces");
              } catch {
                setError(t("The demo identity could not be switched."));
              }
            }}
            disabled={busy}
            aria-label={t("Simulated user identity")}
          >
            {identities.map((identity) => (
              <option key={identity.id} value={identity.id}>
                {identity.name}
              </option>
            ))}
          </select>
        </label>
        <Link href="/status/recovery" className={styles.bannerLink}>
          {t("System states")}
        </Link>
      </div>
    </div>
  );
}
