import { PRESET_LABELS, TERMS } from "@/lib/navigation";
import type { MarketingPayload, PresetKey } from "@/lib/api/types";

const templateCopy: Record<PresetKey, { description: string; bestFor: string; modules: string[] }> = {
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

export const marketingContent: Omit<MarketingPayload, "plans" | "pricingNote"> = {
  headline: "One learning platform for every kind of organization.",
  subhead: "Schools, universities, training centers, companies and communities run on one learning engine, with separate workspaces, roles and branding.",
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
  templates: (Object.keys(PRESET_LABELS) as PresetKey[]).map((key) => ({
    key,
    label: PRESET_LABELS[key],
    description: templateCopy[key].description,
    bestFor: templateCopy[key].bestFor,
    defaultModules: templateCopy[key].modules,
    terminology: { ...TERMS[key] },
  })),
  faqs: [
    {
      question: "Is the price shown final?",
      answer: "No. The figures come from the published plan catalogue; commercial terms and taxes are not final yet.",
    },
    {
      question: "Can one person belong to several organizations?",
      answer: "Yes. A global account can hold multiple memberships and switch between verified workspaces.",
    },
    {
      question: "Does a template change the data model?",
      answer: "No. Templates change defaults, terminology and default modules; canonical IDs and permissions stay the same.",
    },
    {
      question: "Are AI, payments and live classes connected here?",
      answer: "AI and live modules appear when a plan includes them. Their actions stay unavailable until each partner is approved.",
    },
  ],
};
