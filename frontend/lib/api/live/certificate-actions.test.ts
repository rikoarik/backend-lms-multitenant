import { afterEach, describe, expect, it, vi } from "vitest";
import { createLiveRuntime } from "../runtime.live";

const tenantSlug = "original-workspace";
const enrollmentId = "92d989c7-6aa7-4a75-9e06-9cdb19010528";
const certificateId = "8eac633f-2318-48ef-9756-6def5dd84ae9";
const issued = {
  scope: { slug: tenantSlug }, rowId: enrollmentId, certificateId,
  status: "issued", message: "Certificate issued.",
};
const issue = { tenantSlug, intent: "issue", certificateId: enrollmentId } as const;
const revoke = { tenantSlug, intent: "revoke", certificateId, reason: "issued in error" } as const;
const action = () => createLiveRuntime().ports.actions.issueCertificate;

function reply(status: number, body: unknown) {
  const fetch = vi.fn<typeof globalThis.fetch>().mockResolvedValue(new Response(JSON.stringify(body), { status }));
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

afterEach(() => vi.unstubAllGlobals());

describe("live certificate changes", () => {
  it("issues in the displayed workspace and returns the certificate ID rather than the enrollment ID", async () => {
    const fetch = reply(200, { data: issued });
    await expect(action()(issue)).resolves.toEqual({ status: "issued", requestId: certificateId, message: issued.message });
    expect(fetch).toHaveBeenCalledExactlyOnceWith(
      expect.stringMatching(new RegExp(`/tenants/${tenantSlug}/learning/certificates$`)),
      expect.objectContaining({ method: "POST" }),
    );
    expect(JSON.parse(String(fetch.mock.calls[0]?.[1]?.body))).toEqual({ rowId: enrollmentId, intent: "issue" });
  });

  it("requires revocation to identify the certificate that was requested", async () => {
    const receipt = { ...issued, rowId: certificateId, status: "revoked" };
    const fetch = reply(200, { data: receipt });
    await expect(action()(revoke)).resolves.toMatchObject({ status: "revoked", requestId: certificateId });
    expect(JSON.parse(String(fetch.mock.calls[0]?.[1]?.body))).toEqual({ rowId: certificateId, intent: "revoke", reason: revoke.reason });
    reply(200, { data: { ...receipt, certificateId: enrollmentId } });
    await expect(action()(revoke)).rejects.toThrow("The certificate change could not be recorded.");
  });

  it.each([
    null,
    { ...issued, status: "revoked" },
    { ...issued, scope: { slug: "different-workspace" } },
    { ...issued, rowId: "different-enrollment" },
    { ...issued, certificateId: undefined },
    { ...issued, certificateId: "not-a-uuid" },
  ])("does not report issuance without a matching receipt: %j", async (data) => {
    reply(200, { data });
    await expect(action()(issue)).rejects.toThrow("The certificate change could not be recorded.");
  });

  it("blocks missing scope locally and preserves an authoritative conflict", async () => {
    const fetch = reply(409, { error: { code: "conflict", message: "This learner already holds a certificate." } });
    await expect(action()({ ...issue, tenantSlug: undefined })).resolves.toMatchObject({ status: "blocked" });
    expect(fetch).not.toHaveBeenCalled();
    await expect(action()(issue)).resolves.toEqual({ status: "blocked", message: "This learner already holds a certificate." });
    expect(fetch).toHaveBeenCalledTimes(1);
  });
});
