import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { readToken, writeToken } from "@/lib/api/live/client";
import type { AuthPayload } from "@/lib/api/types";
import { createLiveRuntime } from "@/lib/api/runtime.live";
import { I18nProvider } from "@/lib/i18n/provider";
import SignInPage from "@/app/auth/sign-in/page";
import { setupHref } from "@/lib/auth-entry";

const app = vi.hoisted(() => {
  const state: { demoPayload: AuthPayload | null } = { demoPayload: null };
  return { state, refreshSession: vi.fn(), replace: vi.fn(), verifyMfa: vi.fn() };
});
vi.mock("@/lib/api/context", () => ({
  useApp: () => {
    const ports = createLiveRuntime().ports;
    return {
      isDemo: app.state.demoPayload !== null,
      ports: app.state.demoPayload ? {
        ...ports,
        actions: {
          ...ports.actions,
          startSignIn: async () => ({ status: "mfa_required", challengeId: "challenge-fixture", hint: "" }),
          verifyMfa: app.verifyMfa,
        },
      } : ports,
      refreshSession: app.refreshSession,
    };
  },
  usePorts: () => createLiveRuntime().ports,
  useScreenData: () => ({ data: app.state.demoPayload, status: "success" }),
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace: app.replace }) }));

function response(status: number, body: unknown) {
  return new Response(JSON.stringify(body), { status });
}

async function renderAuth(query: Record<string, string | string[]> = {}) {
  const page = await SignInPage({ searchParams: Promise.resolve(query) });
  render(<I18nProvider initialLocale="en">{page}</I18nProvider>);
  return userEvent.setup();
}

beforeEach(() => {
  window.localStorage.clear();
  app.state.demoPayload = null;
  app.replace.mockReset();
  app.verifyMfa.mockReset();
  app.refreshSession.mockReset().mockResolvedValue(undefined);
});

it("offers the workspace setup entry instead of a separate registration form", async () => {
  vi.stubGlobal("fetch", vi.fn());
  const user = await renderAuth();
  expect(screen.queryByRole("button", { name: "Create an account" })).not.toBeInTheDocument();
  expect(screen.getAllByText("Workspace preview").length).toBeGreaterThan(0);
  expect(screen.queryByText("Weekly learning activity")).not.toBeInTheDocument();
  expect(screen.queryByText("Synthetic preview")).not.toBeInTheDocument();
  await user.click(screen.getByRole("link", { name: "Set up a workspace" }));
  expect(screen.getByRole("link", { name: "Set up a workspace" })).toHaveAttribute("href", setupHref);
});

it("validates both sign-in fields inline and translates their errors without submitting", async () => {
  const fetch = vi.fn<typeof globalThis.fetch>();
  vi.stubGlobal("fetch", fetch);
  const user = await renderAuth();
  const email = screen.getByLabelText(/^Email/);
  const password = screen.getByLabelText(/^Password/);

  expect(screen.queryByRole("button", { name: "Verify your email" })).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Continue" }));
  await waitFor(() => expect(email).toHaveFocus());
  for (const input of [email, password]) {
    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(input).toHaveAccessibleDescription("This field is required.");
  }
  await user.click(screen.getByRole("button", { name: "Bahasa Indonesia" }));
  expect(email).toHaveAccessibleDescription("Kolom ini wajib diisi.");
  await user.type(email, "person@example.org");
  expect(email).not.toHaveAttribute("aria-invalid");
  expect(password).toHaveAttribute("aria-invalid", "true");
  expect(fetch).not.toHaveBeenCalled();
});

it("validates the MFA code inline in the existing fixture flow", async () => {
  app.state.demoPayload = {
    variant: "sign-in", productName: "DexSkill", supportEmail: "support@example.org", demoResetToken: "",
    demoAccounts: [{ email: "person@example.org", password: "fixture-password", label: "Learner", persona: "Learner" }],
  };
  const user = await renderAuth();
  await user.click(screen.getByRole("button", { name: "Continue" }));
  const code = await screen.findByRole("textbox", { name: "Verification code" });
  const submit = screen.getByRole("button", { name: "Verify and continue" });
  await user.click(submit);
  expect(code).toHaveAccessibleDescription("This field is required.");
  await user.type(code, "123");
  await user.click(submit);
  expect(code).toHaveAccessibleDescription("Enter the six-digit code.");
  expect(app.verifyMfa).not.toHaveBeenCalled();
  await user.click(screen.getByRole("button", { name: "Fill demo code 246810" }));
  expect(code).not.toHaveAttribute("aria-invalid");
});

describe("live password recovery", () => {
  it("acknowledges a request without reporting delivery or showing a development token", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(response(503, { error: { code: "unavailable" } }))
      .mockResolvedValueOnce(response(200, { data: { status: "sent_generic", devToken: "not-for-the-ui" } }));
    vi.stubGlobal("fetch", fetch);
    const user = await renderAuth();
    await user.click(screen.getByRole("button", { name: "Forgot password" }));
    const email = screen.getByRole("textbox", { name: "Account email" });
    const request = screen.getByRole("button", { name: "Request a reset code" });
    expect(screen.queryByRole("button", { name: "Enter a reset code" })).not.toBeInTheDocument();
    await user.click(request);
    expect(email).toHaveAccessibleDescription("This field is required.");
    await user.type(email, "invalid-email");
    await user.click(request);
    expect(email).toHaveAccessibleDescription("Enter a valid email address.");
    expect(fetch).not.toHaveBeenCalled();
    await user.clear(email);
    await user.type(email, "person@example.org");
    await user.click(request);
    expect(await screen.findByText(/temporarily unavailable/)).toBeVisible();
    expect(screen.queryByRole("button", { name: "Enter a reset code" })).not.toBeInTheDocument();
    expect(email).toHaveValue("person@example.org");
    await user.click(request);
    expect(await screen.findByRole("heading", { name: "Check your email" })).toBeVisible();
    expect(screen.getByText(/If this address is eligible and a reset code arrives/)).toBeVisible();
    expect(screen.queryByText(/not-for-the-ui|has been sent/)).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Enter a reset code" }));
    expect(screen.getByRole("textbox", { name: "Reset code" })).toHaveValue("");
    expect(String(fetch.mock.calls[0]?.[0])).toMatch(/\/auth\/password-reset\/request$/);
  });

  it("accepts an existing code, keeps inputs on error, and clears local session only when reset succeeds", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(response(200, { data: { status: "sent_generic" } }))
      .mockResolvedValueOnce(response(400, { error: { code: "invalid_recovery_token" } }))
      .mockResolvedValueOnce(response(400, { error: { code: "validation" } }))
      .mockResolvedValueOnce(response(200, { data: { status: "unexpected" } }))
      .mockResolvedValueOnce(response(200, { data: { status: "done" } }));
    vi.stubGlobal("fetch", fetch);
    const user = await renderAuth();
    writeToken("old-session");
    await user.click(screen.getByRole("button", { name: "Forgot password" }));
    await user.type(screen.getByRole("textbox", { name: "Account email" }), "person@example.org");
    await user.click(screen.getByRole("button", { name: "Request a reset code" }));
    await user.click(await screen.findByRole("button", { name: "Enter a reset code" }));
    fetch.mockClear();
    const code = screen.getByRole("textbox", { name: "Reset code" });
    const password = screen.getByLabelText(/^New password/);
    const confirm = screen.getByLabelText(/^Confirm new password/);
    const submit = screen.getByRole("button", { name: "Change password" });
    await user.click(submit);
    for (const input of [code, password, confirm]) {
      expect(input).toHaveAttribute("aria-invalid", "true");
      expect(input).toHaveAccessibleDescription("This field is required.");
    }
    expect(fetch).not.toHaveBeenCalled();
    await user.type(code, " expired-code ");
    await user.type(password, "isolated1password");
    await user.type(confirm, "mismatch");
    await user.click(submit);
    expect(screen.getByText("Passwords do not match.")).toBeVisible();
    expect(fetch).not.toHaveBeenCalled();
    await user.clear(confirm);
    await user.type(confirm, "isolated1password");
    await user.click(submit);
    expect(await screen.findByText(/reset code is invalid/)).toBeVisible();
    expect(code).toHaveValue(" expired-code ");
    expect(readToken()).toBe("old-session");
    expect(String(fetch.mock.calls[0]?.[0])).toMatch(/\/auth\/password-reset\/complete$/);
    expect(JSON.parse(String(fetch.mock.calls[0]?.[1]?.body))).toEqual({
      token: "expired-code", password: "isolated1password", confirm: "isolated1password",
    });
    await user.clear(code);
    await user.type(code, "valid-code");
    await user.click(submit);
    expect(await screen.findByText(/both entries match/)).toBeVisible();
    await user.click(submit);
    expect(await screen.findByText(/The reset could not be completed/)).toBeVisible();
    expect(readToken()).toBe("old-session");
    await user.click(submit);
    expect(await screen.findByRole("heading", { name: "Password changed" })).toBeVisible();
    expect(readToken()).toBeNull();
    expect(app.refreshSession).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("textbox", { name: "Reset code" })).not.toBeInTheDocument();
  });
});
