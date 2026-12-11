import { afterEach, describe, expect, it, vi } from "vitest";
import { createLiveRuntime } from "../runtime.live";

const input = {
  tenantSlug: "original-workspace",
  assessmentId: "assessment-a",
  attemptId: "attempt-a",
  answers: [{ questionId: "question-a", values: ["option-a", "option-b"] }],
  flagged: ["question-a"],
};
const attempt = {
  id: input.attemptId,
  assessmentId: input.assessmentId,
  attemptNumber: 1,
};
const timestamp = "2026-12-08T10:30:00Z";
const path = `/tenants/${input.tenantSlug}/learning/attempts/${input.attemptId}`;
const actions = () => createLiveRuntime().ports.actions;

function reply(status: number, body: unknown) {
  const fetch = vi.fn<typeof globalThis.fetch>().mockResolvedValue(new Response(JSON.stringify(body), { status }));
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

afterEach(() => vi.unstubAllGlobals());

describe("live attempt mutations", () => {
  it("saves answers for the displayed attempt without looking up a newer attempt or workspace", async () => {
    const fetch = reply(200, { data: { attempt: { ...attempt, state: "in_progress", autosavedAt: timestamp } } });
    await expect(actions().saveAttempt(input)).resolves.toMatchObject({ status: "saved" });
    expect(fetch).toHaveBeenCalledExactlyOnceWith(expect.stringContaining(path), expect.objectContaining({ method: "PUT" }));
    expect(JSON.parse(String(fetch.mock.calls[0]?.[1]?.body))).toEqual({ answers: input.answers, flagged: input.flagged });
  });

  it.each(["submitted", "graded"])("confirms a %s response for the displayed attempt", async (state) => {
    const fetch = reply(200, { data: { attempt: { ...attempt, state, submittedAt: timestamp } } });
    await expect(actions().submitAttempt(input)).resolves.toMatchObject({ status: "recorded", requestId: input.attemptId });
    expect(fetch).toHaveBeenCalledExactlyOnceWith(expect.stringContaining(`${path}/submit`), expect.objectContaining({ method: "POST" }));
  });

  it.each(["saveAttempt", "submitAttempt"] as const)("does not retry or reroute %s when Go rejects a closed attempt", async (action) => {
    const fetch = reply(409, { error: { code: "conflict", message: "this attempt is no longer in progress" } });
    await expect(actions()[action](input)).resolves.toEqual({ status: "blocked", message: "this attempt is no longer in progress" });
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it.each(["saveAttempt", "submitAttempt"] as const)("blocks %s without an exact workspace and attempt", async (action) => {
    const fetch = vi.fn();
    vi.stubGlobal("fetch", fetch);
    await expect(actions()[action]({ ...input, attemptId: undefined })).resolves.toMatchObject({ status: "blocked" });
    await expect(actions()[action]({ ...input, tenantSlug: undefined })).resolves.toMatchObject({ status: "blocked" });
    expect(fetch).not.toHaveBeenCalled();
  });

  it("does not report a save if Go acknowledges a different attempt", async () => {
    reply(200, { data: { attempt: { ...attempt, id: "attempt-b", state: "in_progress", autosavedAt: timestamp } } });
    await expect(actions().saveAttempt(input)).rejects.toThrow("Answers could not be saved.");
  });

  it.each([
    null,
    { ...attempt, assessmentId: "assessment-b", state: "submitted", submittedAt: timestamp },
    { ...attempt, state: "submitted" },
    { ...attempt, state: "in_progress", submittedAt: timestamp },
  ])("does not report a final submission for an unconfirmed response: %j", async (receipt) => {
    reply(200, { data: { attempt: receipt } });
    await expect(actions().submitAttempt(input)).rejects.toThrow("The attempt could not be submitted.");
  });
});
