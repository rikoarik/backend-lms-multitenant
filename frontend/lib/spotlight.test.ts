import { describe, expect, it } from "vitest";
import { buildMembership, TENANTS } from "@/mocks/fixtures";
import type { SessionVM } from "@/lib/api/types";
import { translate } from "@/lib/i18n/messages";
import { buildSpotlightItems, filterSpotlightItems } from "./spotlight";

function makeSession(overrides: Partial<SessionVM> = {}): SessionVM {
  const school = TENANTS.find((tenant) => tenant.id === "t_nusantara");
  const training = TENANTS.find((tenant) => tenant.id === "t_aurora");
  if (!school || !training) throw new Error("fixtures missing");
  const active = buildMembership(school, ["owner", "admin"], ["manage", "teach", "learn"]);
  const secondary = buildMembership(training, ["instructor"], ["teach"]);
  return {
    user: {
      id: "u_rani",
      name: "Rani Prameswari",
      email: "rani@nusantara.example",
      initials: "RP",
      locale: "en",
      timeZone: "Asia/Jakarta",
      platformAccess: false,
    },
    memberships: [active, secondary],
    activeTenantId: active.tenantId,
    activeBranchId: "all",
    mode: "manage",
    ...overrides,
  };
}

describe("spotlight search index and filtering", () => {
  it("scopes learner results without exposing admin settings or platform items", () => {
    const training = TENANTS.find((tenant) => tenant.id === "t_aurora");
    if (!training) throw new Error("fixtures missing");
    const learnerMembership = buildMembership(training, ["learner"], ["learn"]);
    const session = makeSession({
      memberships: [learnerMembership],
      activeTenantId: learnerMembership.tenantId,
      mode: "learn",
    });

    const items = buildSpotlightItems({
      session,
      activeMembership: learnerMembership,
      variant: "tenant",
      pathname: `/t/${learnerMembership.slug}/learn`,
      locale: "en",
      collapsed: false,
    });

    expect(items.some((item) => item.group === "Settings")).toBe(false);
    expect(items.some((item) => item.group === "Platform")).toBe(false);
    expect(items.some((item) => item.label === "My learning")).toBe(true);
    expect(items.some((item) => item.group === "Account")).toBe(true);
  });

  it("includes Platform destinations for platform admins even inside a tenant workspace", () => {
    const session = makeSession();
    session.user.platformAccess = true;
    const activeMembership = session.memberships[0]!;

    const items = buildSpotlightItems({
      session,
      activeMembership,
      variant: "tenant",
      pathname: `/t/${activeMembership.slug}/overview`,
      locale: "en",
      collapsed: false,
    });

    const platformItems = items.filter((item) => item.group === "Platform");
    expect(platformItems.some((item) => item.label === "Tenants")).toBe(true);
    expect(platformItems.some((item) => item.label === "Platform settings")).toBe(true);
  });

  it("discovers destinations across permitted modes and deduplicates shared hrefs", () => {
    const session = makeSession({ mode: "manage" });
    const activeMembership = session.memberships[0]!;

    const items = buildSpotlightItems({
      session,
      activeMembership,
      variant: "tenant",
      pathname: `/t/${activeMembership.slug}/overview`,
      locale: "en",
      collapsed: false,
    });

    const navHrefs = items
      .filter((item) => item.action.kind === "navigate")
      .map((item) => (item.action.kind === "navigate" ? item.action.href : ""));

    expect(navHrefs).toContain(`/t/${activeMembership.slug}/learn/courses`);
    expect(navHrefs).toContain(`/t/${activeMembership.slug}/teach`);
    expect(new Set(navHrefs).size).toBe(navHrefs.length);
  });

  it("does not offer a demo-only teacher attendance grant in live Spotlight", () => {
    const school = TENANTS.find((tenant) => tenant.preset === "school");
    if (!school) throw new Error("school fixture missing");
    const teacher = buildMembership(school, ["instructor"], ["teach"]);
    const activeMembership = { ...teacher, modules: ["learning"] };
    const session = makeSession({ memberships: [activeMembership], activeTenantId: school.id, mode: "teach" });
    const itemsFor = (isDemo: boolean) => buildSpotlightItems({
      session, activeMembership, variant: "tenant", pathname: `/t/${school.slug}/teach`,
      locale: "en", collapsed: false, isDemo,
    });
    expect(itemsFor(false).some((item) => item.label === "Attendance")).toBe(false);
    expect(itemsFor(true).some((item) => item.label === "Attendance")).toBe(true);
  });

  it("supports bilingual keyword matching and ranks direct label matches first", () => {
    const session = makeSession();
    const activeMembership = session.memberships[0]!;
    const items = buildSpotlightItems({
      session,
      activeMembership,
      variant: "tenant",
      pathname: `/t/${activeMembership.slug}/overview`,
      locale: "en",
      collapsed: false,
    });

    const brandingMatches = filterSpotlightItems(items, "branding");
    expect(brandingMatches[0]?.label).toBe("Branding");

    const indonesianSettings = filterSpotlightItems(items, "pengaturan", (m) => translate("id", m));
    expect(indonesianSettings.some((item) => item.group === "Settings")).toBe(true);
    expect(indonesianSettings.some((item) => item.label === "Profile & preferences")).toBe(true);

    const languageSwitch = filterSpotlightItems(items, "bahasa");
    expect(languageSwitch.some((item) => item.id.startsWith("action:locale:"))).toBe(true);
  });
});
