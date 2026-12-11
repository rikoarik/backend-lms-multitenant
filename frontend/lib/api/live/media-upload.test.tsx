import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { MediaScreen } from "@/features/learning/screens-records";
import { I18nProvider } from "@/lib/i18n/provider";
import { writeToken } from "./client";
import { createLiveRuntime } from "../runtime.live";
import type { MediaPayload } from "../types";

const data = {
  scope: {
    tenantName: "Test workspace", slug: "test-workspace", preset: "creator", lifecycle: "active",
    roleLabel: "Owner", branchLabel: "All branches", branchScope: "all",
    grants: {
      author: true, publish: true, offerings: true, enrollments: true, questionBank: true,
      assessments: true, assignments: true, evaluation: true, grades: true, gradesPublish: true,
      calendar: true, media: true, certificates: true, teach: true,
    },
  },
  quota: { usedGb: 0, limitGb: 1, usedLabel: "0 GB", limitLabel: "1 GB", percent: 0, tone: "neutral", note: "" },
  assets: [], selected: null,
  table: { caption: "Assets", columns: [], rows: [], total: 0, page: 1, pageSize: 10, emptyTitle: "No assets", emptyDescription: "" },
  upload: { acceptedTypes: "PDF", maxSizeLabel: "", requirements: [] },
  notices: [], notes: [], stateLegend: [],
} satisfies MediaPayload;

vi.mock("@/lib/api/context", () => ({
  useApp: () => ({ isDemo: false, ports: createLiveRuntime().ports, scopeKey: "test-workspace" }),
  useScreenData: () => ({ status: "success", data }),
}));
vi.mock("next/navigation", () => ({ useSearchParams: () => new URLSearchParams() }));

const upload = {
  assetId: "88c8de44-88e8-4967-a3e4-394716f8193d",
  uploadUrl: "/api/v1/media/uploads/c1a59a54-c300-4d12-95cc-79f968ab9094.a5b6",
  maxBytes: 9,
};
const file = new File(["%PDF-1.7\n"], "lesson.pdf", { type: "application/pdf" });

function response(status: number, body: unknown) {
  return new Response(JSON.stringify(body), { status });
}

beforeEach(() => {
  writeToken("test-session");
  vi.stubEnv("NEXT_PUBLIC_LMS_API_URL", "https://api.example.test/api/v1");
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
  window.localStorage.clear();
});

describe("live media upload", () => {
  it("uses the existing button and sends file bytes before confirming scanning", async () => {
    let complete: (value: Response) => void = () => { throw new Error("PUT did not start"); };
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(response(201, { data: upload }))
      .mockImplementationOnce(() => new Promise((resolve) => { complete = resolve; }));
    vi.stubGlobal("fetch", fetch);
    const { container } = render(<I18nProvider initialLocale="en"><MediaScreen /></I18nProvider>);
    const user = userEvent.setup();
    const picker = container.querySelector<HTMLInputElement>('input[type="file"]');
    if (!picker) throw new Error("File picker not found");
    const opened = vi.fn();
    picker.addEventListener("click", opened);
    const descriptor = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "scrollIntoView");
    Object.defineProperty(HTMLElement.prototype, "scrollIntoView", { configurable: true, value: vi.fn() });
    try {
      await user.click(screen.getByRole("combobox", { name: "Kind" }));
      await user.click(await screen.findByRole("option", { name: "PDF" }));
    } finally {
      if (descriptor) Object.defineProperty(HTMLElement.prototype, "scrollIntoView", descriptor);
      else Reflect.deleteProperty(HTMLElement.prototype, "scrollIntoView");
    }
    await user.click(screen.getByRole("button", { name: "Queue upload" }));
    expect(opened).toHaveBeenCalledOnce();
    expect(fetch).not.toHaveBeenCalled();
    await user.upload(picker, file);
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
    expect(screen.getByLabelText(/File name/)).toHaveValue(file.name);
    expect(screen.getByRole("button", { name: "Queueing…" })).toBeDisabled();
    expect(screen.queryByText("Upload accepted for scanning.")).not.toBeInTheDocument();
    const [post, put] = fetch.mock.calls;
    if (!post || !put) throw new Error("Reservation and ingestion calls are required");
    expect(post[0]).toBe("https://api.example.test/api/v1/tenants/test-workspace/media/uploads");
    expect(new Headers(post[1]?.headers).get("Authorization")).toBe("Bearer test-session");
    expect(JSON.parse(String(post[1]?.body))).toEqual({ fileName: file.name, sizeBytes: file.size, kind: "pdf" });
    expect(put[0]).toBe(`https://api.example.test${upload.uploadUrl}`);
    expect(put[1]).toMatchObject({ method: "PUT", body: file, credentials: "omit", redirect: "error" });
    const headers = new Headers(put[1]?.headers);
    expect(headers.get("Content-Type")).toBe("application/octet-stream");
    expect(headers.has("Authorization")).toBe(false);
    complete(response(202, { data: { id: upload.assetId, state: "processing" } }));
    expect(await screen.findByText("Upload accepted for scanning.")).toBeVisible();
    expect(screen.getByRole("button", { name: "Queue upload" })).toBeEnabled();
  });

  const request = () => createLiveRuntime().ports.actions.requestMediaUpload({ file, tenantSlug: data.scope.slug, kind: "pdf" });

  it("does not send bytes if the reservation is rejected", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>().mockResolvedValueOnce(response(409, { error: { message: "Quota exceeded" } }));
    vi.stubGlobal("fetch", fetch);
    await expect(request()).resolves.toEqual({ status: "blocked", message: "Quota exceeded" });
    expect(fetch).toHaveBeenCalledOnce();
  });

  it.each([
    null,
    { ...upload, uploadUrl: "https://other.example.test/upload" },
    { ...upload, assetId: undefined },
    { ...upload, assetId: "not-a-uuid" },
    { ...upload, maxBytes: file.size - 1 },
  ])("does not send bytes for an invalid reservation: %j", async (data) => {
    const fetch = vi.fn<typeof globalThis.fetch>().mockResolvedValueOnce(response(201, { data }));
    vi.stubGlobal("fetch", fetch);
    await expect(request()).rejects.toThrow("invalid upload reservation");
    expect(fetch).toHaveBeenCalledOnce();
  });

  it.each([400, 409])("preserves a %s ingestion failure without reporting scanning", async (status) => {
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(response(201, { data: upload }))
      .mockResolvedValueOnce(response(status, { error: { message: "File not accepted" } }));
    vi.stubGlobal("fetch", fetch);
    await expect(request()).resolves.toMatchObject({ status: status === 400 ? "validation_error" : "blocked", message: "File not accepted" });
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it.each([{ id: "other-asset", state: "processing" }, { id: upload.assetId, state: "uploading" }, undefined])(
    "does not accept an unconfirmed 202 response: %j", async (data) => {
      const fetch = vi.fn<typeof globalThis.fetch>()
        .mockResolvedValueOnce(response(201, { data: upload }))
        .mockResolvedValueOnce(response(202, { data }));
      vi.stubGlobal("fetch", fetch);
      await expect(request()).rejects.toThrow("Upload could not be confirmed");
    },
  );

  it("does not report success when the ingestion outcome is unknown", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(response(201, { data: upload }))
      .mockRejectedValueOnce(new TypeError("Network disconnected"));
    vi.stubGlobal("fetch", fetch);
    await expect(request()).rejects.toThrow("Upload could not be confirmed");
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it("does not send bytes if the scope was left during reservation", async () => {
    const controller = new AbortController();
    const fetch = vi.fn<typeof globalThis.fetch>().mockImplementationOnce(async () => {
      controller.abort();
      return response(201, { data: upload });
    });
    vi.stubGlobal("fetch", fetch);
    await expect(createLiveRuntime().ports.actions.requestMediaUpload({
      file, tenantSlug: data.scope.slug, kind: "pdf", signal: controller.signal,
    })).rejects.toThrow();
    expect(fetch).toHaveBeenCalledOnce();
    expect(fetch.mock.calls[0]?.[1]?.signal).toBe(controller.signal);
  });

  it("does not report queued if the scope was left during ingestion", async () => {
    const controller = new AbortController();
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(response(201, { data: upload }))
      .mockImplementationOnce(async () => {
        controller.abort();
        return response(202, { data: { id: upload.assetId, state: "processing" } });
      });
    vi.stubGlobal("fetch", fetch);
    await expect(createLiveRuntime().ports.actions.requestMediaUpload({
      file, tenantSlug: data.scope.slug, kind: "pdf", signal: controller.signal,
    })).rejects.toThrow();
    expect(fetch).toHaveBeenCalledTimes(2);
    expect(fetch.mock.calls[1]?.[1]?.signal).toBe(controller.signal);
  });
});
