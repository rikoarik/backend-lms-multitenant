"use client";

import { useRouter } from "next/navigation";
import { useEffect, type ReactNode } from "react";
import { LoadingState } from "@/components/ui/states";
import { useApp } from "@/lib/api/context";

export function WorkspaceLanding({ children, area }: { children: ReactNode; area: "authoring" | "learning" }) {
  const { isDemo, activeMembership } = useApp();
  const router = useRouter();
  const slug = activeMembership?.slug;

  useEffect(() => {
    if (isDemo || !slug) return;
    const path = area === "authoring" ? "learning/courses" : "learn/courses";
    router.replace(`/t/${slug}/${path}`);
  }, [area, isDemo, router, slug]);

  if (isDemo) return children;
  return <LoadingState label="Resolving workspace home" rows={3} />;
}
