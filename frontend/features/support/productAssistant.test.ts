import { describe, expect, it } from "vitest";
import {
  answerProductQuestion,
  getQuickQuestions,
  normalizeQuestion,
} from "./productAssistant";

describe("product assistant", () => {
  it("answers a product question from the curated guide", () => {
    const en = answerProductQuestion("What is DexSkill?", "en");
    expect(en.kind).toBe("answer");
    expect(en.text).toMatch(/multi-tenant learning platform/i);
    expect(en.text).not.toContain("<");

    const id = answerProductQuestion("Apa itu DexSkill?", "id");
    expect(id.kind).toBe("answer");
    expect(id.text).toMatch(/platform pembelajaran multi-tenant/i);
  });

  it("answers pricing with the published plans link instead of quoting a figure", () => {
    const reply = answerProductQuestion("How much does it cost?", "en");
    expect(reply).toMatchObject({
      kind: "answer",
      entryId: "plans",
      link: { href: "/#plans", label: "See plans" },
    });
    expect(reply.text).not.toMatch(/\d{3}/);
  });

  it("refuses code requests without calling a model", () => {
    const reply = answerProductQuestion("Buatkan script Python untuk login", "id");
    expect(reply.kind).toBe("refused");
    expect(reply.text).toMatch(/tidak bisa menulis atau memeriksa kode/);
  });

  it("refuses fenced code even without a code verb", () => {
    expect(answerProductQuestion("```js alert(1)```", "en").kind).toBe("refused");
  });

  it("refuses creative writing requests", () => {
    const reply = answerProductQuestion("Tulis puisi tentang laut", "id");
    expect(reply.kind).toBe("refused");
    expect(reply.text).toMatch(/hanya menjawab pertanyaan tentang produk DexSkill/);
  });

  it("refuses clearly off-topic questions", () => {
    const weather = answerProductQuestion("What is the weather today?", "en");
    expect(weather.kind).toBe("refused");
    expect(weather.text).toMatch(/only answer questions about the DexSkill product/);

    expect(answerProductQuestion("What is the price of bitcoin?", "en").kind).toBe("refused");
  });

  it("falls back instead of inventing an answer for an unknown product question", () => {
    const reply = answerProductQuestion("What is your favourite colour?", "en");
    expect(reply.kind).toBe("fallback");
    expect(reply.text).toMatch(/couldn't find/);
  });

  it("matches Indonesian product questions", () => {
    expect(answerProductQuestion("Apakah ada aplikasi mobile?", "id")).toMatchObject({
      kind: "answer",
      entryId: "mobile",
    });
    expect(answerProductQuestion("Bagaimana isolasi antar-organisasi?", "id")).toMatchObject({
      kind: "answer",
      entryId: "tenants",
    });
    expect(answerProductQuestion("Sertifikat", "id")).toMatchObject({
      kind: "answer",
      entryId: "certificates",
    });
  });

  it("returns four localized quick questions", () => {
    expect(getQuickQuestions("en").map((item) => item.text)).toEqual([
      "What is DexSkill?",
      "Which sectors are supported?",
      "What plans and prices are available?",
      "What is not available in the preview?",
    ]);
    expect(getQuickQuestions("id")[0]?.text).toBe("Apa itu DexSkill?");
  });

  it("normalizes punctuation, case and accents", () => {
    expect(normalizeQuestion("Apa itu DexSkill?!")).toBe("apa itu dexskill");
  });

  it("handles empty input as a fallback", () => {
    expect(answerProductQuestion("   ", "en").kind).toBe("fallback");
  });
});
