import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BrandingScreen } from "@/features/tenant/BrandingScreen";
import { buildSession } from "@/mocks/fixtures";
import { createDemoRuntime } from "@/mocks/adapter";
import { AppProviders } from "../context";
import { createLiveRuntime } from "../runtime.live";
import { clearToken, writeToken } from "./client";

const slug = "displayed-workspace";
const otherSlug = "active-workspace";
const timestamp = "2026-12-10T09:00:00Z";
const initial = {
  accent: "#1767c5", onAccent: "#ffffff", terminology: { course: "Initial course" },
  productName: "Initial product", locale: "en", timeZone: "UTC", updatedAt: "2026-12-09T09:00:00Z",
};
const latest = {
  ...initial, terminology: { teacher: "Mentor", course: "Program" },
  productName: "Latest product", locale: "id", timeZone: "Asia/Makassar",
};
const routing = { tenantSlug: slug, role: "owner", canEdit: true, domains: [] };
const runtime = createLiveRuntime();
const save = runtime.ports.actions.saveBranding;

function reply(data: unknown, status = 200) {
  return new Response(JSON.stringify(status === 200 ? { data } : { error: data }), { status });
}

function mockFetch() {
  const fetch = vi.fn<typeof globalThis.fetch>();
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

function defer<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((settle) => { resolve = settle; });
  return { promise, resolve };
}

function workspace(id: string, tenantSlug: string) {
  return {
    tenantId: id, slug: tenantSlug, tenantName: tenantSlug, preset: "school", lifecycle: "active",
    role: "owner", modes: ["manage"], modules: [], planName: "", unreadNotifications: 0, joinedAt: timestamp,
  };
}

function stubReads(fetch: ReturnType<typeof mockFetch>, onBranding: (tenantSlug: string) => Promise<Response>) {
  fetch.mockImplementation(async (input, init) => {
    const path = new URL(String(input), "http://api.test").pathname;
    if (path.endsWith("/auth/me")) {
      return reply({
        user: { id: "owner", email: "owner@example.test", displayName: "Owner", emailVerified: true },
        workspace: { activeTenantId: "active", activeBranchId: "", mode: "manage" },
      });
    }
    if (path.endsWith("/account/workspaces")) {
      return reply({ canCreate: false, memberships: [workspace("active", otherSlug), workspace("route", slug)] });
    }
    if (path.endsWith("/branches")) return reply({ branches: [] });
    if (init?.method === "GET" && path.endsWith(`/tenants/${slug}/branding`)) return onBranding(slug);
    if (init?.method === "GET" && path.endsWith(`/tenants/${otherSlug}/branding`)) return onBranding(otherSlug);
    throw new Error(`Unexpected request: ${init?.method} ${path}`);
  });
}

const renderBranding = (tenantSlug = slug, demoRuntime = runtime) => (
  <AppProviders runtime={demoRuntime} initialSession={buildSession()}>
    <BrandingScreen tenantSlug={tenantSlug} />
  </AppProviders>
);

afterEach(() => clearToken());

describe("TN-05 live branding port", () => {
  it.each([" #0F62FE ", "  "])("merges accent %j with current Go fields on the explicit route", async (input) => {
    const accent = input.trim().toLowerCase();
    const fetch = mockFetch()
      .mockResolvedValueOnce(reply({ ...routing, branding: latest }))
      .mockResolvedValueOnce(reply({ branding: { ...latest, accent, updatedAt: timestamp } }));
    const controller = new AbortController();
    await expect(save({
      tenantSlug: slug, accent: input,
      demoSettings: { terminology: { learner: "Demo" }, locale: "en", timeZone: "UTC" },
    }, controller.signal)).resolves.toMatchObject({
      status: "saved", accent, savedAt: new Date(timestamp).toLocaleString(),
    });
    expect(fetch.mock.calls.map(([url, init]) => [String(url), init?.method])).toEqual([
      [`/api/v1/tenants/${slug}/branding`, "GET"], [`/api/v1/tenants/${slug}/branding`, "PUT"],
    ]);
    expect(fetch.mock.calls[0]?.[1]?.signal).toBe(controller.signal);
    expect(fetch.mock.calls[1]?.[1]?.signal).toBe(controller.signal);
    expect(JSON.parse(String(fetch.mock.calls[1]?.[1]?.body))).toEqual({
      accent, productName: latest.productName, locale: latest.locale, timeZone: latest.timeZone,
      terminology: [{ key: "teacher", value: "Mentor" }, { key: "course", value: "Program" }],
    });
  });

  it("blocks missing scope, mismatched GET scope, and a read-only role without a PUT", async () => {
    const fetch = mockFetch()
      .mockResolvedValueOnce(reply({ ...routing, tenantSlug: otherSlug, branding: latest }))
      .mockResolvedValueOnce(reply({ ...routing, canEdit: false, branding: latest }));
    await expect(save({ tenantSlug: "", accent: "" })).resolves.toMatchObject({ status: "blocked" });
    expect(fetch).not.toHaveBeenCalled();
    await expect(save({ tenantSlug: slug, accent: "" })).resolves.toMatchObject({ status: "blocked" });
    await expect(save({ tenantSlug: slug, accent: "" })).resolves.toMatchObject({ status: "blocked" });
    expect(fetch.mock.calls.map((call) => call[1]?.method)).toEqual(["GET", "GET"]);
  });

  it("never replaces settings when the fresh GET fails or returns invalid settings", async () => {
    const fetch = mockFetch()
      .mockResolvedValueOnce(reply({ message: "Sign in again." }, 401))
      .mockResolvedValueOnce(reply({ ...routing, branding: { ...latest, terminology: [] } }));
    await expect(save({ tenantSlug: slug, accent: "" })).resolves.toMatchObject({ status: "requires_reauth" });
    await expect(save({ tenantSlug: slug, accent: "" })).rejects.toThrow("Nothing was submitted");
    expect(fetch.mock.calls.map((call) => call[1]?.method)).toEqual(["GET", "GET"]);
  });

  it("stops a delayed merge after the authenticated identity changes", async () => {
    writeToken("first-identity");
    const fetch = mockFetch();
    const get = defer<Response>();
    fetch.mockReturnValueOnce(get.promise);
    const pending = save({ tenantSlug: slug, accent: "" });
    writeToken("second-identity");
    get.resolve(reply({ ...routing, branding: latest }));
    await expect(pending).resolves.toMatchObject({ status: "blocked" });
    expect(fetch).toHaveBeenCalledTimes(1);
  });

  it("keeps validation and permission errors from the authoritative PUT", async () => {
    mockFetch()
      .mockResolvedValueOnce(reply({ ...routing, branding: latest }))
      .mockResolvedValueOnce(reply({ message: "Accent contrast is too low." }, 400))
      .mockResolvedValueOnce(reply({ ...routing, branding: latest }))
      .mockResolvedValueOnce(reply({ message: "Permission revoked." }, 403));
    await expect(save({ tenantSlug: slug, accent: "#777777" })).resolves.toMatchObject({
      status: "validation_error", fields: ["accent"],
    });
    await expect(save({ tenantSlug: slug, accent: "" })).resolves.toMatchObject({
      status: "blocked", message: "Permission revoked.",
    });
  });
});

describe("TN-05 live branding screen", () => {
  it("uses the route rather than the active workspace and discards to the normalized PUT receipt", async () => {
    const fetch = mockFetch();
    stubReads(fetch, async (tenantSlug) => reply({ ...routing, tenantSlug, branding: initial }));
    render(renderBranding());
    const input = await screen.findByLabelText("Accent hex value");
    expect(input).toHaveValue(initial.accent);
    expect(screen.getByLabelText("Course", { exact: true })).toBeDisabled();
    expect(screen.getByLabelText("Default locale")).toBeDisabled();
    expect(screen.getByLabelText("Default time zone")).toBeDisabled();
    expect(fetch.mock.calls.some(([url]) => String(url).endsWith(`/tenants/${otherSlug}/branding`))).toBe(false);

    const saveButton = screen.getByRole("button", { name: "Save branding" });
    fireEvent.change(input, { target: { value: "#777777" } });
    expect(saveButton).toBeDisabled();
    expect(screen.getByRole("button", { name: "Save now" })).toBeDisabled();

    fetch.mockResolvedValueOnce(reply({ ...routing, branding: latest }));
    fetch.mockResolvedValueOnce(reply({ branding: { ...latest, accent: "#0f62fe", updatedAt: timestamp } }));
    fireEvent.change(input, { target: { value: " #0F62FE " } });
    fireEvent.click(saveButton);
    expect(await screen.findByText("Branding saved.")).toBeVisible();
    expect(input).toHaveValue("#0f62fe");
    expect(screen.getByText(/^Last saved/)).toHaveTextContent(new Date(timestamp).toLocaleString());
    expect(saveButton).toBeDisabled();

    fireEvent.change(input, { target: { value: "#0F6B5C" } });
    fireEvent.click(screen.getByRole("button", { name: "Discard changes" }));
    expect(input).toHaveValue("#0f62fe");

    const newest = { ...latest, terminology: { course: "Newest course" } };
    fetch.mockResolvedValueOnce(reply({ ...routing, branding: newest }));
    fetch.mockResolvedValueOnce(reply({ branding: { ...newest, accent: "", onAccent: "", updatedAt: timestamp } }));
    fireEvent.click(screen.getByRole("button", { name: "Use platform default" }));
    fireEvent.click(saveButton);
    expect(await screen.findByText("Branding saved. The platform accent is in use.")).toBeVisible();
    expect(input).toHaveValue("");

    fireEvent.change(input, { target: { value: "#0F6B5C" } });
    fireEvent.click(screen.getByRole("button", { name: "Discard changes" }));
    expect(input).toHaveValue("");
    expect(screen.getByLabelText("Course", { exact: true })).toHaveValue(initial.terminology.course);
  });

  it("keeps non-accent settings editable and resettable in the explicit demo runtime", async () => {
    render(renderBranding("nusantara", createDemoRuntime()));
    const terms = await screen.findByLabelText("Learner label");
    expect(terms).toBeEnabled();
    expect(screen.getByLabelText("Default locale")).toBeEnabled();
    fireEvent.change(terms, { target: { value: "Changed learner" } });
    fireEvent.click(screen.getByRole("button", { name: "Discard changes" }));
    expect(terms).toHaveValue("Student");
  });

  it("clears the old draft and stops a delayed GET before PUT when navigating to a different tenant", async () => {
    const fetch = mockFetch();
    stubReads(fetch, async (tenantSlug) => reply({
      ...routing, tenantSlug, branding: { ...initial, accent: tenantSlug === slug ? initial.accent : "#0f6b5c" },
    }));
    const view = render(renderBranding());
    const input = await screen.findByLabelText("Accent hex value");
    const delayedRead = defer<Response>();
    fetch.mockReturnValueOnce(delayedRead.promise);
    fireEvent.change(input, { target: { value: "#0F62FE" } });
    fireEvent.click(screen.getByRole("button", { name: "Save branding" }));
    const signal = fetch.mock.lastCall?.[1]?.signal;
    expect(signal?.aborted).toBe(false);

    view.rerender(renderBranding(otherSlug));
    expect(signal?.aborted).toBe(true);
    expect(screen.queryByLabelText("Accent hex value")).not.toBeInTheDocument();
    await act(async () => delayedRead.resolve(reply({ ...routing, branding: latest })));
    expect(await screen.findByLabelText("Accent hex value")).toHaveValue("#0f6b5c");
    expect(screen.getByRole("button", { name: "Save branding" })).toBeDisabled();
    expect(screen.queryByText("Branding result")).not.toBeInTheDocument();
    expect(fetch.mock.calls.some(([, init]) => init?.method === "PUT")).toBe(false);
  });
});
