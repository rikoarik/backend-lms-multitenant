import { describe, expect, it } from "vitest";
import { buildMembership, PRESETS, TENANTS } from "@/mocks/fixtures";
import {
  accountGroups,
  crumbs,
  platformGroups,
  tenantNavigation,
  TERMS,
  type NavGroup,
} from "./navigation";

const labels = (groups: NavGroup[]) => groups.flatMap((group) => group.items.map((item) => item.label));

describe("navigation derives from entitlement, role and mode", () => {
  const school = TENANTS.find((tenant) => tenant.id === "t_nusantara");
  const training = TENANTS.find((tenant) => tenant.id === "t_aurora");
  if (!school || !training) throw new Error("fixtures missing");

  it("owner in manage mode sees school-specific and settings groups", () => {
    const membership = buildMembership(school, ["owner", "admin"], ["manage", "teach", "learn"]);
    const groups = tenantNavigation(membership, "nusantara", "manage");
    expect(groups.some((group) => group.label === "School")).toBe(true);
    expect(labels(groups)).toContain("Guardians");
    expect(labels(groups)).toContain("Subscription");
    expect(labels(groups)).not.toContain("Supervisor team dashboard");
  });

  it("finance role sees billing but not organization role management", () => {
    const membership = buildMembership(school, ["finance"], ["manage"]);
    const items = labels(tenantNavigation(membership, "nusantara", "manage"));
    expect(items).toContain("Subscription");
    expect(items).not.toContain("Roles & permissions");
  });

  it("learner mode never exposes manage authoring routes", () => {
    const membership = buildMembership(training, ["learner"], ["learn"]);
    const items = labels(tenantNavigation(membership, "aurora", "learn"));
    expect(items).toContain("My learning");
    expect(items).not.toContain("Gradebook");
    expect(items).not.toContain("Members");
  });

  it("guardian gets the linked-child portal instead of learner tables", () => {
    const membership = buildMembership(school, ["guardian"], ["learn"]);
    const items = labels(tenantNavigation(membership, "nusantara", "learn"));
    expect(items).toContain("Linked child");
    expect(items).not.toContain("My learning");
  });

  it("teach mode uses terminology but not organization billing", () => {
    const membership = buildMembership(school, ["instructor"], ["teach"]);
    const items = labels(tenantNavigation(membership, "nusantara", "teach"));
    expect(items.some((item) => item.includes("My subject"))).toBe(true);
    expect(items).not.toContain("Subscription");
  });

  it("platform and account navigation are separate from tenant navigation", () => {
    expect(labels(platformGroups)).toContain("Tenants");
    expect(labels(platformGroups)).not.toContain("My learning");
    expect(labels(accountGroups)).toEqual(["Profile & preferences", "Workspaces", "Sign in & security"]);
  });

  it("templates change vocabulary, not ids", () => {
    expect(TERMS.school.course).toBe("Subject");
    expect(TERMS.higher_ed.course).toBe("Course");
    expect(TERMS.corporate.learner).toBe("Employee");
  });

  it("preset terminology and navigation terms never drift apart", () => {
    // `PRESETS` (onboarding/marketing) and `TERMS` (navigation) are two hand-maintained copies.
    // This guard fails the moment they disagree, instead of shipping one vocabulary on the
    // marketing page and another inside the workspace.
    const byKey = new Map(PRESETS.map((preset) => [preset.key, preset.terminology]));
    const fields = ["learner", "instructor", "course", "group", "organization"] as const;
    const drift: string[] = [];
    for (const [key, terms] of Object.entries(TERMS)) {
      const preset = byKey.get(key as keyof typeof TERMS);
      if (!preset) {
        drift.push(`${key}: missing from PRESETS`);
        continue;
      }
      for (const field of fields) {
        if (preset[field] !== terms[field]) {
          drift.push(`${key}.${field}: PRESETS="${preset[field]}" TERMS="${terms[field]}"`);
        }
      }
    }
    expect(drift, `Terminology drift:\n${drift.join("\n")}`).toEqual([]);
  });

  it("breadcrumbs cap depth and never repeat the tenant slug", () => {
    const result = crumbs("/t/nusantara/learning/courses/123", "nusantara");
    expect(result.map((item) => item.label)).toEqual(["Learning", "Courses", "Detail"]);
  });
});
