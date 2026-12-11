import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { AppProviders } from "@/lib/api/context";
import { I18nProvider } from "@/lib/i18n/provider";
import { createDemoRuntime } from "@/mocks/adapter";
import { buildSession } from "@/mocks/fixtures";
import {
  AIAuthoringScreen,
  AIReviewScreen,
  AISettingsScreen,
  AITutorScreen,
} from "./screens";

const runtime = () => createDemoRuntime();

async function asLearner() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_dimas");
  return ports;
}

async function asInstructor() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_sari");
  return ports;
}

describe("FE07 AI access and restriction", () => {
  it("denies a guardian the tutor and allows a learner", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_nadia");
    await expect(ports.data.get("AI-01")).rejects.toMatchObject({ code: "denied" });

    const learner = await asLearner();
    const tutor = await learner.data.get("AI-01");
    expect(tutor.contextLabel).toBeTruthy();
    expect(tutor.sources.length).toBeGreaterThan(0);
  });

  it("blocks the tutor until consent is recorded", async () => {
    const ports = await asLearner();
    const before = await ports.data.get("AI-01");
    expect(before.restriction).toBe("consent");
    expect(before.composerDisabledReason).toBeTruthy();

    await ports.actions.updateAIConsent({ granted: true });
    const after = await ports.data.get("AI-01");
    expect(after.restriction).toBe("none");

    const sent = await ports.actions.sendTutorMessage({ message: "Explain the balance model." });
    expect(sent.status).toBe("recorded");
    expect(sent.message).toMatch(/no model was called/i);
  });

  it("never generates an answer or calls a provider", async () => {
    const ports = await asLearner();
    await ports.actions.updateAIConsent({ granted: true });
    await ports.actions.sendTutorMessage({ message: "Why does the equation stay balanced?" });
    const tutor = await ports.data.get("AI-01");
    const assistant = tutor.messages.find((message) => message.role === "assistant");
    expect(assistant?.content).toMatch(/no model is connected/i);
    expect(tutor.policy).toMatch(/never sends a message on its own/i);
  });
});

describe("FE07 authoring and review", () => {
  it("produces a draft that is never auto-published", async () => {
    const ports = await asInstructor();
    const queued = await ports.actions.runAuthoringJob({ prompt: "Draft a lesson on fractions", kind: "lesson" });
    expect(queued.status).toBe("recorded");

    const payload = await ports.data.get("AI-02");
    expect(payload.job.state).toBe("complete");
    expect(payload.drafts.length).toBeGreaterThan(0);
    expect(payload.policy).toMatch(/never publishes/i);

    const inserted = await ports.actions.insertDraft({ draftId: payload.drafts[0]!.title });
    expect(inserted.status).toBe("saved");
    expect(inserted.message).toMatch(/nothing was published/i);
  });

  it("requires a reason to reject a suggestion and never changes a grade", async () => {
    const ports = await asInstructor();
    const missing = await ports.actions.decideSuggestion({ suggestionId: "sug_1", decision: "reject", reason: "" });
    expect(missing.status).toBe("validation_error");

    const accepted = await ports.actions.decideSuggestion({
      suggestionId: "sug_1",
      decision: "accept",
      reason: "Clearer objective",
    });
    expect(accepted.status).toBe("recorded");

    const payload = await ports.data.get("AI-03");
    const suggestion = payload.suggestions.find((entry) => entry.id === "sug_1");
    expect(suggestion?.state).toBe("accepted");
    expect(payload.policy).toMatch(/no grade is changed/i);
  });
});

describe("FE07 tenant isolation and context restriction", () => {
  it("keeps AI state per tenant", async () => {
    const ports = await asInstructor();
    await ports.actions.runAuthoringJob({ prompt: "NUSANTARA confidential fractions lesson", kind: "lesson" });
    const before = await ports.data.get("AI-02");
    expect(before.prompt).toMatch(/NUSANTARA confidential/i);

    await ports.session.switchTenant("t_aurora");
    const after = await ports.data.get("AI-02");
    expect(after.prompt).not.toMatch(/NUSANTARA confidential/i);
    expect(after.drafts).toHaveLength(0);
  });

  it("keeps each learner's thread separate", async () => {
    const ports = await asLearner();
    await ports.actions.updateAIConsent({ granted: true });
    await ports.actions.sendTutorMessage({ message: "DIMAS-PRIVATE question about fractions" });

    const mine = await ports.data.get("AI-01");
    expect(mine.messages.some((message) => message.content.includes("DIMAS-PRIVATE"))).toBe(true);

    // u_sari has an instructor preview but a different identity; her thread must be empty.
    await ports.demo?.switchIdentity("u_sari");
    const theirs = await ports.data.get("AI-01");
    expect(theirs.messages.some((message) => message.content.includes("DIMAS-PRIVATE"))).toBe(false);
  });

  it("enforces the authoring quota", async () => {
    const ports = await asInstructor();
    const initial = await ports.data.get("AI-02");
    expect(initial.quota.used).toBe(2);
    // Seed state starts at 2 of 5, so three more jobs are allowed.
    for (let index = 0; index < 3; index += 1) {
      const run = await ports.actions.runAuthoringJob({ prompt: `Draft number ${index} for fractions`, kind: "lesson" });
      expect(run.status).toBe("recorded");
    }
    const blocked = await ports.actions.runAuthoringJob({ prompt: "One job too many for fractions", kind: "lesson" });
    expect(blocked.status).toBe("blocked");
    expect(blocked.message).toMatch(/quota reached/i);
  });
});

describe("FE07 tenant AI settings", () => {
  it("never returns a credential and keeps security consent mandatory", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_rani");
    const settings = await ports.data.get("AI-04");
    const serialised = JSON.stringify(settings);
    expect(serialised).not.toMatch(/sk-[a-z0-9]{8,}/i);
    expect(settings.providers.every((provider) => provider.maskedPlaceholder.length > 0)).toBe(true);
    expect(settings.verifyDisabledReason).toMatch(/no secret is read/i);

    const retention = await ports.actions.updateAIRetention({ days: 400 });
    expect(retention.status).toBe("validation_error");

    const saved = await ports.actions.updateAIRetention({ days: 14 });
    expect(saved.status).toBe("saved");
    expect((await ports.data.get("AI-04")).retention.days).toBe(14);
  });

  it("denies a learner the settings screen", async () => {
    const ports = await asLearner();
    await expect(ports.data.get("AI-04")).rejects.toMatchObject({ code: "denied" });
    await expect(ports.actions.updateAIProvider({ providerId: "prov_primary", enabled: false })).rejects.toMatchObject({
      code: "denied",
    });
  });
});
describe("FE07 exam restriction is server-derived", () => {
  it("restricts the tutor while an assessment attempt is open and restores it after submit", async () => {
    const ports = await asLearner();
    await ports.actions.updateAIConsent({ granted: true });
    const open = await ports.data.get("AI-01");
    expect(open.restriction).toBe("none");

    // Opening the attempt is the demo's server-side "attempt in progress" signal.
    await ports.data.get("LE-06", { id: "as_algebra_check" });
    const during = await ports.data.get("AI-01");
    expect(during.restriction).toBe("exam");
    expect(during.restrictionReason).toMatch(/assessment attempt/i);
    expect(during.composerDisabledReason).toMatch(/assessment attempt/i);

    // A client-supplied filter cannot opt out of the restriction.
    const bypass = await ports.data.get("AI-01", { filter: "none" });
    expect(bypass.restriction).toBe("exam");

    await ports.actions.submitAttempt({
      assessmentId: "as_algebra_check",
      answers: [{ questionId: "q_1", value: "x = 4" }],
      flagged: [],
    });
    const after = await ports.data.get("AI-01");
    expect(after.restriction).toBe("none");
  });
});

describe("FE07 screens render with the shared UI", () => {
  function mount(ui: ReactNode) {
    return render(
      <AppProviders runtime={createDemoRuntime()} initialSession={buildSession()}>
        {ui}
      </AppProviders>,
    );
  }

  it("renders the tutor, authoring, review and settings screens", async () => {
    mount(<AITutorScreen />);
    expect(await screen.findByRole("heading", { level: 1, name: "Contextual tutor" })).toBeInTheDocument();

    mount(<AIAuthoringScreen />);
    expect(await screen.findByRole("heading", { level: 1, name: "Draft assistant" })).toBeInTheDocument();

    mount(<AIReviewScreen />);
    expect(await screen.findByRole("heading", { level: 1, name: "Suggestion queue" })).toBeInTheDocument();

    mount(<AISettingsScreen />);
    expect(await screen.findByRole("heading", { level: 1, name: "Tenant AI configuration" })).toBeInTheDocument();
  });

  it("keeps consent interactive in the explicit demo", async () => {
    mount(<AISettingsScreen />);
    const grant = await screen.findByRole("button", { name: "Grant consent" });
    expect(grant).toBeEnabled();
    fireEvent.click(grant);
    expect(await screen.findByRole("button", { name: "Withdraw consent" })).toBeEnabled();
  });

  it("renders provider rows, quota and notes in Indonesian without leaking credentials", async () => {
    render(
      <I18nProvider initialLocale="id">
        <AppProviders runtime={createDemoRuntime()} initialSession={buildSession()}>
          <AISettingsScreen />
        </AppProviders>
      </I18nProvider>,
    );

    expect(await screen.findByRole("heading", { level: 1, name: "Konfigurasi AI tenant" })).toBeInTheDocument();
    expect(screen.getByText("Status persetujuan tidak disediakan")).toBeInTheDocument();
    expect(screen.getByText("Model teks utama")).toBeInTheDocument();
    expect(screen.getByText("Terkonfigurasi")).toBeInTheDocument();
    expect(screen.getByText("sk-… terkonfigurasi (nilai tidak pernah dikembalikan)")).toBeInTheDocument();
    expect(screen.getByText("Penyedia embedding")).toBeInTheDocument();
    expect(screen.getByText("Hilang")).toBeInTheDocument();
    expect(screen.getByText("belum dikonfigurasi")).toBeInTheDocument();
    expect(screen.getByText("7 dari 10 tersisa hari ini")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Kredensial penyedia tidak pernah ditampilkan. " +
          "Hanya status terkonfigurasi/belum ada dan penanda tersamarkan yang ditampilkan.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Verifikasi penyedia membutuhkan kredensial aktif dan koneksi keluar. " +
          "Demo ini tidak memiliki keduanya, jadi tidak ada rahasia yang dibaca atau ditampilkan.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Berikan persetujuan")).toBeInTheDocument();
    expect(document.body.textContent).not.toMatch(/sk-[a-z0-9]{8,}/i);
  });
});

describe("FE07 live restriction is server-derived", () => {
  it("restricts the tutor while the learner is in a live room and restores it on the way out", async () => {
    const ports = await asLearner();
    await ports.actions.updateAIConsent({ granted: true });
    expect((await ports.data.get("AI-01")).restriction).toBe("none");

    // Opening the room is the demo's server-side "learner is in a live session" signal.
    await ports.data.get("LV-03", { id: "lv_algebra_01" });
    const during = await ports.data.get("AI-01");
    expect(during.restriction).toBe("live");
    expect(during.restrictionReason).toMatch(/live session/i);
    expect(during.composerDisabledReason).toMatch(/live session/i);

    // Returning to the lobby clears the presence signal.
    await ports.data.get("LV-02", { id: "lv_algebra_01" });
    expect((await ports.data.get("AI-01")).restriction).toBe("none");
  });

  it("does not lock the tutor when staff preview a room", async () => {
    const ports = await asInstructor();
    await ports.data.get("LV-03", { id: "lv_algebra_01" });
    expect((await ports.data.get("AI-01")).restriction).toBe("none");
  });
});
