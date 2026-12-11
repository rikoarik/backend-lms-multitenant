import type { Locale } from "@/lib/api/types";
import { PRODUCT_KNOWLEDGE, QUICK_QUESTION_IDS } from "./productKnowledge";

export type AssistantReply =
  | {
      kind: "answer";
      entryId: string;
      text: string;
      link?: { href: string; label: string };
    }
  | { kind: "refused"; text: string }
  | { kind: "fallback"; text: string };

export interface QuickQuestion {
  id: string;
  text: string;
}

const CODE_INTENT =
  /\b(buatkan|buat|bikin|tulis|write|create|build|generate|perbaiki|fix|debug|jelaskan|explain|contoh|sample)\b/;

const CODE_TOKEN =
  /\b(kode|koding|coding|ngoding|program|script|javascript|typescript|python|java|golang|php|sql|html|css|react|nodejs|docker|git|npm|regex|function|aplikasi|application|website|app)\b/;

const CREATIVE_INTENT =
  /\b(buatkan|buat|bikin|tulis|write|create|generate|karang|ceritakan)\b/;

const CREATIVE_TOKEN =
  /\b(puisi|cerita|cerpen|esai|pantun|lagu|resep|lelucon|joke|dongeng|novel)\b/;

const OFF_TOPIC = /\b(cuaca|weather|bitcoin|crypto|saham|forex)\b/;

const COPY = {
  codeRefusal: {
    en: "I can't write or review code. I only answer questions about the DexSkill product — try sectors, modules, roles, plans, trial or onboarding.",
    id: "Saya tidak bisa menulis atau memeriksa kode. Saya hanya menjawab pertanyaan tentang produk DexSkill — coba sektor, modul, peran, paket, trial, atau onboarding.",
  },
  scopeRefusal: {
    en: "I only answer questions about the DexSkill product. For anything else, the team can help on WhatsApp when that channel is enabled.",
    id: "Saya hanya menjawab pertanyaan tentang produk DexSkill. Untuk hal lain, tim dapat membantu lewat WhatsApp bila kanal itu aktif.",
  },
  fallback: {
    en: "I couldn't find that in the DexSkill product guide. Try naming the part you mean — sectors, modules, roles, plans, trial or onboarding.",
    id: "Saya belum menemukan itu di panduan produk DexSkill. Coba sebutkan bagiannya — sektor, modul, peran, paket, trial, atau onboarding.",
  },
} as const;

/** Lowercase, strip diacritics and punctuation so ID/EN phrasing matches evenly. */
export function normalizeQuestion(value: string): string {
  return value
    .toLowerCase()
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[^a-z0-9]+/g, " ")
    .trim();
}

function scoreEntry(normalized: string, keywords: string[]): number {
  const haystack = ` ${normalized} `;
  let score = 0;
  for (const raw of keywords) {
    const keyword = normalizeQuestion(raw);
    if (!keyword) continue;
    if (!haystack.includes(` ${keyword} `)) continue;
    score += keyword.includes(" ") ? 3 : 1;
  }
  return score;
}

export function getQuickQuestions(locale: Locale): QuickQuestion[] {
  return QUICK_QUESTION_IDS.flatMap((id) => {
    const entry = PRODUCT_KNOWLEDGE.find((item) => item.id === id);
    return entry ? [{ id, text: entry.question[locale] }] : [];
  });
}

/**
 * Deterministic product guide. It never calls a model and never answers outside
 * the curated product facts; unmatched or non-product input falls back to the
 * team hand-off instead of inventing an answer.
 */
export function answerProductQuestion(input: string, locale: Locale): AssistantReply {
  const normalized = normalizeQuestion(input);

  if (!normalized) {
    return { kind: "fallback", text: COPY.fallback[locale] };
  }

  if (/```/.test(input) || (CODE_INTENT.test(normalized) && CODE_TOKEN.test(normalized))) {
    return { kind: "refused", text: COPY.codeRefusal[locale] };
  }

  if (CREATIVE_INTENT.test(normalized) && CREATIVE_TOKEN.test(normalized)) {
    return { kind: "refused", text: COPY.scopeRefusal[locale] };
  }

  if (OFF_TOPIC.test(normalized)) {
    return { kind: "refused", text: COPY.scopeRefusal[locale] };
  }

  let best: { entryId: string; score: number } | null = null;
  for (const entry of PRODUCT_KNOWLEDGE) {
    const score = scoreEntry(normalized, entry.keywords);
    if (score < (entry.minScore ?? 2)) continue;
    if (!best || score > best.score) {
      best = { entryId: entry.id, score };
    }
  }

  if (!best) {
    return { kind: "fallback", text: COPY.fallback[locale] };
  }

  const entry = PRODUCT_KNOWLEDGE.find((item) => item.id === best?.entryId);
  if (!entry) {
    return { kind: "fallback", text: COPY.fallback[locale] };
  }

  return {
    kind: "answer",
    entryId: entry.id,
    text: entry.answer[locale],
    ...(entry.link
      ? { link: { href: entry.link.href, label: entry.link.label[locale] } }
      : {}),
  };
}
