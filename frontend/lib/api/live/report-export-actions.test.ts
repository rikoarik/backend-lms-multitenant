import { afterEach, describe, expect, it, vi } from "vitest";
import { createLiveRuntime } from "../runtime.live";

const tenantSlug = "displayed-workspace";
const input = { tenantSlug, definitionId: "rep_completion", format: "csv" } as const;
const queued = {
  scope: { slug: tenantSlug },
  jobId: "dfa0bba2-fcef-410b-b6a6-39c56f6d1fea",
  definitionId: input.definitionId,
  format: input.format,
  status: "queued",
  created: true,
  message: "Export queued.",
};
const request = createLiveRuntime().ports.actions.requestReportExport;

function reply(status: number, body: unknown) {
  const fetch = vi.fn<typeof globalThis.fetch>().mockResolvedValue(new Response(JSON.stringify(body), { status }));
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

afterEach(() => vi.unstubAllGlobals());

describe("live report export requests", () => {
  it("queues the selected report in the displayed workspace and returns the job ID", async () => {
    const fetch = reply(201, { data: queued });
    await expect(request(input)).resolves.toEqual({ status: "queued", requestId: queued.jobId, message: queued.message });
    expect(fetch).toHaveBeenCalledExactlyOnceWith(
      expect.stringMatching(new RegExp(`/tenants/${tenantSlug}/reports/exports$`)),
      expect.objectContaining({ method: "POST" }),
    );
    expect(JSON.parse(String(fetch.mock.calls[0]?.[1]?.body))).toEqual({ definitionId: input.definitionId, format: input.format });
  });

  it("reports reuse as recorded instead of claiming a new job was queued", async () => {
    const message = "This export is already queued.";
    reply(200, { data: { ...queued, created: false, status: "recorded", message } });
    await expect(request(input)).resolves.toEqual({ status: "recorded", requestId: queued.jobId, message });
  });

  it.each([
    null,
    { ...queued, scope: { slug: "other-workspace" } },
    { ...queued, definitionId: "rep_scores" },
    { ...queued, format: "xlsx" },
    { ...queued, jobId: "rep_completion" },
    { ...queued, created: false },
    { ...queued, status: "recorded" },
    { ...queued, status: "ready" },
  ])("rejects an unconfirmed export receipt: %j", async (data) => {
    reply(201, { data });
    await expect(request(input)).rejects.toThrow("The export could not be requested.");
  });

  it("blocks missing scope without posting and surfaces a server denial", async () => {
    const fetch = reply(403, { error: { code: "denied", message: "An administrator grant is required." } });
    await expect(request({ ...input, tenantSlug: undefined })).resolves.toMatchObject({ status: "blocked" });
    expect(fetch).not.toHaveBeenCalled();
    await expect(request(input)).resolves.toEqual({ status: "blocked", message: "An administrator grant is required." });
    expect(fetch).toHaveBeenCalledTimes(1);
  });
});
