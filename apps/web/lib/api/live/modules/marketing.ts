/**
 * ON-01 — public SaaS marketing page (the site root).
 *
 * Owner: Lead. This is the only screen an anonymous visitor can reach, so it
 * must work without a session. Plan data comes from the public catalog
 * endpoint (`GET /public/plans`, which serves only published plan versions);
 * everything else is product copy that carries no tenant data.
 *
 * Honest limits:
 * - the backend exposes no public endpoint for proof points, FAQs or sector
 *   cards, so those are authored copy in this module, not fetched values;
 * - prices are formatted from the server's integer minor units and never
 *   recalculated; the note under them says commercial pricing is not final.
 */
import { PRESET_LABELS, TERMS } from "@/lib/navigation";
import { formatMoneyMinor } from "@/lib/platform";
import type { PresetKey, PlanCardVM, TemplateCardVM } from "../../types";
import { api, toPortError } from "../client";
import type { ActionPort, ScreenPayloads } from "../../ports";
import type { ScreenLoaderMap } from "../screens";
import { resolveActiveSlug, withSession } from "../session";
import type { BranchesDTO, TenantBrandingDTO, TenantModulesDTO } from "../client";
import type { ChecklistItemVM } from "../../types";

/** A published plan version as returned by `GET /public/plans`. */
interface PublicPlanDTO {
  id: string;
  planKey: string;
  planName: string;
  version: number;
  status: string;
  currency: string;
  priceMonthMinor: number | null;
  priceYearMinor: number | null;
  trialDays: number | null;
  publishedAt: string | null;
  modules: string[];
  limits: { key: string; label: string; value: number; unit: string }[];
}

const MODULE_LABELS: Record<string, string> = {
  learning: "Course authoring and delivery",
  assessment: "Question banks, attempts and grading",
  ai: "Contextual AI tutor and authoring",
  live: "Live classes and recordings",
  commerce: "Course commerce and orders",
  community: "Community feed and groups",
  media: "Media library",
};

const TEMPLATE_COPY: Record<PresetKey, { description: string; bestFor: string; modules: string[] }> = {
  school: {
    description: "Terms, classes and guardian flows for a school.",
    bestFor: "Schools and K-12 groups",
    modules: ["learning", "assessment"],
  },
  higher_ed: {
    description: "Semesters, credit hours and faculties.",
    bestFor: "Universities and colleges",
    modules: ["learning", "assessment", "live"],
  },
  training_center: {
    description: "Batches, trainers and certificates.",
    bestFor: "Training providers",
    modules: ["learning", "assessment"],
  },
  corporate: {
    description: "Teams, compliance paths and competency matrices.",
    bestFor: "Company L&D teams",
    modules: ["learning", "assessment"],
  },
  creator: {
    description: "Cohorts, storefront and customer access.",
    bestFor: "Independent creators",
    modules: ["learning", "commerce"],
  },
  community: {
    description: "Membership, feed and group events.",
    bestFor: "Communities and associations",
    modules: ["community", "learning"],
  },
};

function templates(): TemplateCardVM[] {
  return (Object.keys(PRESET_LABELS) as PresetKey[]).map((key) => ({
    key,
    label: PRESET_LABELS[key],
    description: TEMPLATE_COPY[key].description,
    bestFor: TEMPLATE_COPY[key].bestFor,
    defaultModules: TEMPLATE_COPY[key].modules,
    terminology: { ...TERMS[key] },
  }));
}

function priceLabel(plan: PublicPlanDTO): string {
  if (plan.priceMonthMinor === null) return "Contact sales";
  if (plan.currency !== "IDR") {
    // Never relabel a currency the server did not price in.
    return `${plan.currency} ${plan.priceMonthMinor} minor units / month`;
  }
  return `${formatMoneyMinor(plan.priceMonthMinor, "IDR")} / month`;
}

function toPlanCard(plan: PublicPlanDTO, index: number, total: number): PlanCardVM {
  const features = plan.modules.map((key) => MODULE_LABELS[key] ?? `Includes the ${key} module`);
  return {
    id: plan.planKey,
    name: plan.planName,
    audience: plan.modules.length ? `Includes ${plan.modules.join(", ")}` : "Core platform access",
    priceLabel: priceLabel(plan),
    priceNote: plan.priceYearMinor === null ? "Billed monthly" : "Monthly price shown; yearly available",
    features,
    limits: plan.limits.map((limit) => `${limit.label}: ${limit.value} ${limit.unit}`),
    ctaLabel: plan.trialDays ? `Start a ${plan.trialDays}-day trial` : "Talk to sales",
    // Highlight the middle card when there are three or more, else the first.
    highlighted: total >= 3 ? index === 1 : index === 0,
    trialDays: plan.trialDays ?? 0,
  };
}

/**
 * The three tiers to show on the landing page.
 *
 * Rule: the most recently published plans win, because that is the catalogue an
 * operator is currently offering; older snapshots may still be published for
 * tenants who are on them. The chosen tiers are then ordered by price so the
 * page reads as a ladder. De-duplicated by plan name.
 */
function pickPlans(plans: PublicPlanDTO[]): PublicPlanDTO[] {
  const byName = new Map<string, PublicPlanDTO>();
  for (const plan of plans) {
    const current = byName.get(plan.planName);
    if (!current || plan.version > current.version) byName.set(plan.planName, plan);
  }
  const recency = (plan: PublicPlanDTO) => (plan.publishedAt ? Date.parse(plan.publishedAt) : 0);
  const newest = [...byName.values()]
    .sort((a, b) => recency(b) - recency(a))
    .slice(0, 3)
    .sort((a, b) => (a.priceMonthMinor ?? Number.MAX_SAFE_INTEGER) - (b.priceMonthMinor ?? Number.MAX_SAFE_INTEGER));
  return newest;
}

export const loaders: ScreenLoaderMap = {
  "ON-01": async (): Promise<ScreenPayloads["ON-01"]> => {
    let plans: PublicPlanDTO[];
    try {
      const data = await api.get<{ plans: PublicPlanDTO[] }>("/public/plans", false);
      plans = data.plans ?? [];
    } catch (error) {
      throw toPortError(error, "Could not load the published plans.");
    }
    const visible = pickPlans(plans);
    return {
      headline: "One learning platform for every kind of organization.",
      subhead:
        "Schools, universities, training centers, companies and communities run on one learning engine, with separate workspaces, roles and branding.",
      proofPoints: [
        {
          title: "Separate tenant workspaces",
          detail: "Branches, roles and data stay scoped; switching never leaks context.",
        },
        {
          title: "Learning that fits the sector",
          detail: "Terminology and defaults follow a template without forking the product.",
        },
        {
          title: "Evidence you can review",
          detail: "Completion, assessment and compliance states are explicit, not inferred from clicks.",
        },
      ],
      plans: visible.map((plan, index) => toPlanCard(plan, index, visible.length)),
      templates: templates(),
      faqs: [
        {
          question: "Is the price shown final?",
          answer:
            "No. The figures come from the published plan catalogue, but commercial pricing and taxes are pending approval.",
        },
        {
          question: "Can one person belong to several organizations?",
          answer: "Yes. A global account can hold multiple memberships and switch between verified workspaces.",
        },
        {
          question: "Does a template change the data model?",
          answer:
            "No. Templates change defaults, terminology and default modules; canonical IDs and permissions stay the same.",
        },
        {
          question: "Are AI, payments and live classes connected here?",
          answer:
            "AI and live modules are listed when a plan includes them, but provider actions stay disabled until their contracts are approved.",
        },
      ],
      pricingNote: visible.length
        ? "Prices are read from the published plan catalogue; commercial terms are not final."
        : "No plans have been published yet. Contact sales for a quote.",
    };
  },
};

// ---------------------------------------------------------------------------
// ON-04 — activation checklist
//
// There is no "checklist" endpoint and no place to persist a tick. The steps are
// therefore derived from records the API already exposes (branding, branches,
// modules, plan), which is also what production would do. `toggleChecklistItem`
// refuses, because a tick that only lives in the browser would be a lie.
// ---------------------------------------------------------------------------

export const actions: Partial<ActionPort> = {
  toggleChecklistItem: async () => ({
    status: "blocked",
    message:
      "Checklist progress is derived from workspace records (branding, branches, modules, plan); the API has no endpoint to tick an item by hand.",
  }),
};

export const loadersOnboarding: ScreenLoaderMap = {
  "ON-04": () =>
    withSession(async (): Promise<ScreenPayloads["ON-04"]> => {
      const slug = await resolveActiveSlug();
      const base = `/tenants/${slug}`;
      const [branches, modules, branding] = await Promise.all([
        api.get<BranchesDTO>(`${base}/branches`),
        api.get<TenantModulesDTO>(`${base}/modules`),
        api.get<TenantBrandingDTO>(`${base}/branding`),
      ]);

      const item = (
        id: string,
        label: string,
        description: string,
        done: boolean,
        href: string,
      ): ChecklistItemVM => ({ id, label, description, state: done ? "done" : "active", href });

      const sections: ScreenPayloads["ON-04"]["sections"] = [
        {
          id: "workspace",
          title: "Workspace profile",
          items: [
            item(
              "profile",
              "Name and accent",
              branding.branding.productName
                ? `Running as “${branding.branding.productName}”.`
                : "Set the product name and accent this workspace shows.",
              Boolean(branding.branding.productName),
              `/t/${slug}/settings/branding`,
            ),
            item(
              "locale",
              "Locale and time zone",
              `Locale ${branding.branding.locale} · ${branding.branding.timeZone}.`,
              Boolean(branding.branding.locale && branding.branding.timeZone),
              `/t/${slug}/settings/branding`,
            ),
          ],
        },
        {
          id: "structure",
          title: "Structure",
          items: [
            item(
              "branch",
              "First branch",
              branches.branches.length
                ? `${branches.branches.length} branch${branches.branches.length === 1 ? "" : "es"} configured.`
                : "Add the branch that will own members and courses.",
              branches.branches.length > 0,
              `/t/${slug}/organization/branches`,
            ),
          ],
        },
        {
          id: "plan",
          title: "Plan and modules",
          items: [
            item(
              "modules",
              "Enable a module",
              modules.summary.enabled > 0
                ? `${modules.summary.enabled} of ${modules.summary.available} modules enabled.`
                : "Nothing is enabled yet, so no learning feature is reachable.",
              modules.summary.enabled > 0,
              `/t/${slug}/modules`,
            ),
            item(
              "plan",
              "Subscription",
              `Plan ${modules.plan.name} · ${modules.plan.status}${
                modules.plan.trialEndsAt ? ` · trial ends ${new Date(modules.plan.trialEndsAt).toISOString().slice(0, 10)}` : ""
              }.`,
              modules.plan.status === "active",
              `/t/${slug}/billing`,
            ),
          ],
        },
      ];

      const items = sections.flatMap((section) => section.items);
      const done = items.filter((entry) => entry.state === "done").length;
      const next = items.find((entry) => entry.state !== "done");
      const blockers: string[] = [];
      if (modules.plan.status === "suspended") blockers.push("The workspace is suspended; only owners can resolve the billing state.");
      if (modules.plan.status === "trial" && modules.plan.trialEndsAt && new Date(modules.plan.trialEndsAt) < new Date()) {
        blockers.push("The trial has ended; pick a plan to keep modules enabled.");
      }

      return {
        completion: { done, total: items.length },
        sections,
        nextAction: next?.href
          ? { label: next.label, href: next.href }
          : { label: "Open the workspace", href: `/t/${slug}/overview` },
        blockers,
      };
    }, "The activation checklist could not be loaded."),
};
