import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { OnboardingSetupPayload, SessionVM } from "@/lib/api/types";
import { createLiveRuntime } from "@/lib/api/runtime.live";
import { I18nProvider } from "@/lib/i18n/provider";
import SetupScreen from "@/app/onboarding/setup/page";

const app = vi.hoisted(() => ({
  state: { session: null as SessionVM | null },
  refreshSession: vi.fn(),
}));

const payload: OnboardingSetupPayload = {
  mode: "live",
  steps: [
    { id: "organization", label: "Organization", status: "current" },
    { id: "template", label: "Template", status: "pending" },
    { id: "branch", label: "Branch & owner", status: "pending" },
    { id: "review", label: "Trial & review", status: "pending" },
  ],
  templates: [
    { key: "school", label: "School", terminology: { course: "Class" } },
    { key: "corporate", label: "Corporate", terminology: { course: "Course" } },
  ],
  requirements: ["A verified owner email", "At least one branch name", "A unique workspace slug"],
};

vi.mock("@/lib/api/context", () => ({
  useApp: () => ({
    isDemo: false,
    ports: createLiveRuntime().ports,
    session: app.state.session,
    sessionStatus: "ready" as const,
    sessionError: null,
    refreshSession: app.refreshSession,
  }),
  usePorts: () => createLiveRuntime().ports,
  useScreenData: () => ({ data: payload, status: "success" as const, error: null, reload: vi.fn() }),
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace: vi.fn() }) }));

const session = (canCreateWorkspace: boolean): SessionVM => ({
  user: { id: "user", name: "Example Owner", email: "owner@example.org", initials: "EO", locale: "en", timeZone: "UTC", platformAccess: false },
  canCreateWorkspace,
  memberships: [],
  activeTenantId: null,
  activeBranchId: "all",
  mode: "learn",
});

function response(status: number, body: unknown) {
  return new Response(JSON.stringify(body), { status });
}

async function renderSetup() {
  const page = await SetupScreen();
  render(<I18nProvider initialLocale="en">{page}</I18nProvider>);
  return userEvent.setup();
}

beforeEach(() => {
  window.sessionStorage.clear();
  app.state.session = null;
  app.refreshSession.mockReset().mockResolvedValue(undefined);
  vi.unstubAllGlobals();
});

describe("setup wizard owner registration", () => {
  it("toggles each password independently without changing values or submitting", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>();
    vi.stubGlobal("fetch", fetch);
    const user = await renderSetup();
    const password = screen.getByLabelText(/^Password/);
    const confirmation = screen.getByLabelText(/^Confirm password/);
    const showPassword = screen.getByRole("button", { name: "Show password" });
    const showConfirmation = screen.getByRole("button", { name: "Show password confirmation" });

    expect(password).toHaveAttribute("type", "password");
    expect(confirmation).toHaveAttribute("type", "password");
    await user.type(screen.getByLabelText(/^Organization name/), "Bina Cendekia Foundation");
    await user.tab();
    expect(screen.getByLabelText(/^Full name/)).toHaveFocus();
    await user.keyboard("Example Owner");
    await user.tab();
    expect(screen.getByLabelText(/^Owner email/)).toHaveFocus();
    await user.keyboard("owner@example.org");
    await user.tab();
    expect(password).toHaveFocus();
    await user.keyboard("test-password1");
    await user.tab();
    expect(showPassword).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(password).toHaveAttribute("type", "text");
    expect(confirmation).toHaveAttribute("type", "password");
    expect(showPassword).toHaveAccessibleName("Hide password");
    await user.tab();
    expect(confirmation).toHaveFocus();
    await user.keyboard("test-password1");
    await user.tab();
    expect(showConfirmation).toHaveFocus();
    await user.keyboard(" ");
    expect(confirmation).toHaveAttribute("type", "text");
    expect(password).toHaveAttribute("type", "text");

    await user.click(screen.getByRole("button", { name: "Hide password" }));
    expect(password).toHaveAttribute("type", "password");
    expect(confirmation).toHaveAttribute("type", "text");
    await user.click(screen.getByRole("button", { name: "Hide password confirmation" }));
    expect(confirmation).toHaveAttribute("type", "password");
    expect(password).toHaveValue("test-password1");
    expect(confirmation).toHaveValue("test-password1");
    expect(screen.queryByText("This field is required.")).not.toBeInTheDocument();
    expect(fetch).not.toHaveBeenCalled();
  });

  it("updates password feedback while typing and marks an incomplete password after leaving the field", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>();
    vi.stubGlobal("fetch", fetch);
    const user = await renderSetup();
    const password = screen.getByLabelText(/^Password/);

    expect(password).toHaveAccessibleDescription("Use at least 10 characters, including a letter and a number or symbol.");
    expect(password).not.toHaveAttribute("aria-invalid");
    await user.type(password, "abc");
    expect(password).toHaveAccessibleDescription("Use at least 10 characters.");
    expect(password).not.toHaveAttribute("aria-invalid");
    await user.tab();
    expect(password).not.toHaveAttribute("aria-invalid");
    await user.tab();
    expect(password).toHaveAttribute("aria-invalid", "true");

    await user.type(password, "defghij");
    expect(password).toHaveAccessibleDescription("Add a number or symbol.");
    await user.type(password, "1");
    expect(password).toHaveAccessibleDescription("Password meets the requirements.");
    expect(password).not.toHaveAttribute("aria-invalid");
    await user.paste("é".repeat(32));
    expect(password).toHaveAccessibleDescription("Choose a shorter password.");
    expect(password).toHaveAttribute("aria-invalid", "true");
    await user.clear(password);
    await user.type(password, "1234567890");
    expect(password).toHaveAccessibleDescription("Add a letter.");
    expect(fetch).not.toHaveBeenCalled();
  });

  it("keeps matching prefixes neutral and rechecks confirmation when either password changes", async () => {
    const user = await renderSetup();
    const password = screen.getByLabelText(/^Password/);
    const confirmation = screen.getByLabelText(/^Confirm password/);
    await user.type(password, "example-password1");
    await user.type(confirmation, "example-");
    expect(confirmation).toHaveAccessibleDescription("Enter the same password again.");
    expect(confirmation).not.toHaveAttribute("aria-invalid");
    await user.type(confirmation, "x");
    expect(confirmation).toHaveAccessibleDescription("Passwords do not match.");
    expect(confirmation).toHaveAttribute("aria-invalid", "true");
    await user.keyboard("{Backspace}");
    expect(confirmation).not.toHaveAttribute("aria-invalid");
    await user.tab();
    expect(confirmation).not.toHaveAttribute("aria-invalid");
    await user.tab();
    expect(confirmation).toHaveAccessibleDescription("Passwords do not match.");
    await user.type(confirmation, "password1");
    expect(confirmation).toHaveAccessibleDescription("Passwords match.");
    expect(confirmation).not.toHaveAttribute("aria-invalid");
    await user.type(password, "2");
    expect(confirmation).toHaveAccessibleDescription("Passwords do not match.");
    await user.type(confirmation, "2");
    expect(confirmation).toHaveAccessibleDescription("Passwords match.");
  });

  it("validates owner account fields inline, then hands the email to verification", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(response(201, { data: { user: { id: "created-user" } } }))
      .mockResolvedValueOnce(response(200, { data: { status: "sent_generic" } }))
      .mockResolvedValueOnce(response(200, { data: { status: "done" } }));
    vi.stubGlobal("fetch", fetch);
    const user = await renderSetup();

    expect(screen.getByRole("heading", { name: "Set up a workspace" })).toBeVisible();
    expect(screen.queryByRole("heading", { name: "Sign in to continue" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Create owner account" }));
    const organization = screen.getByLabelText(/^Organization name/);
    expect(organization).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByLabelText(/^Owner email/)).toHaveAttribute("aria-invalid", "true");
    await waitFor(() => expect(organization).toHaveFocus());
    expect(fetch).not.toHaveBeenCalled();

    await user.type(organization, "Bina Cendekia Foundation");
    await user.type(screen.getByLabelText(/^Owner email/), "owner@example.org");
    await user.type(screen.getByLabelText(/^Full name/), "Example Owner");
    await user.type(screen.getByLabelText(/^Password/), "test-password1");
    await user.type(screen.getByLabelText(/^Confirm password/), "test-password1");
    await user.click(screen.getByRole("button", { name: "Create owner account" }));

    expect(await screen.findByRole("heading", { name: "Verify your email" })).toBeVisible();
    expect(screen.getByText("owner@example.org")).toBeVisible();
    expect(screen.getByText("Bina Cendekia Foundation")).toBeVisible();
    expect(screen.queryByRole("textbox", { name: /^Account email/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: /^Organization name/ })).not.toBeInTheDocument();
    expect(window.sessionStorage.getItem("lms.setup.organization")).toBe("Bina Cendekia Foundation");
    expect(JSON.parse(String(fetch.mock.calls[0]?.[1]?.body))).toEqual({
      displayName: "Example Owner", email: "owner@example.org", password: "test-password1",
    });

    await user.click(screen.getByRole("button", { name: "Request a verification code" }));
    expect(await screen.findByText("Request received. Check your inbox and spam folder.")).toBeVisible();
    await waitFor(() => expect(screen.getByLabelText(/^Email verification code/)).toHaveFocus());
    await user.click(screen.getByRole("button", { name: "Confirm email address" }));
    expect(screen.getByLabelText(/^Email verification code/)).toHaveAccessibleDescription("This field is required.");
    await user.type(screen.getByLabelText(/^Email verification code/), "code-from-inbox");
    await user.click(screen.getByRole("button", { name: "Confirm email address" }));
    expect(await screen.findByRole("heading", { name: "Email verified" })).toBeVisible();
    expect(screen.getByRole("link", { name: "Sign in to continue setup" })).toHaveAttribute(
      "href",
      "/auth/sign-in?intent=setup",
    );
    expect(app.refreshSession).not.toHaveBeenCalled();
  });

  it("lets owners enter a code they already received without requesting another", async () => {
    app.state.session = session(false);
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(response(200, { data: { status: "done" } }));
    vi.stubGlobal("fetch", fetch);
    const user = await renderSetup();
    await user.click(screen.getByRole("button", { name: "I already have a code" }));
    const code = screen.getByLabelText(/^Email verification code/);
    await waitFor(() => expect(code).toHaveFocus());
    expect(fetch).not.toHaveBeenCalled();
    const token = "ab".repeat(32);
    await user.paste(` ${token} `);
    await user.click(screen.getByRole("button", { name: "Confirm email address" }));
    expect(await screen.findByRole("heading", { name: "Email verified" })).toBeVisible();
    expect(fetch).toHaveBeenCalledTimes(1);
    expect(JSON.parse(String(fetch.mock.calls[0]?.[1]?.body))).toEqual({ token });
  });

  it("keeps the saved organization name across the sign-in and verification detour", async () => {
    window.sessionStorage.setItem("lms.setup.organization", "Bina Cendekia Foundation");
    app.state.session = session(false);
    const user = await renderSetup();
    expect(screen.getByText("Bina Cendekia Foundation")).toBeVisible();
    expect(screen.queryByRole("textbox", { name: /^Account email/ })).not.toBeInTheDocument();
    expect(screen.getByText("owner@example.org")).toBeVisible();
    expect(screen.getByRole("button", { name: "Request a verification code" })).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Request a verification code" }));
    expect(screen.queryByRole("link", { name: "Sign in to continue setup" })).not.toBeInTheDocument();
  });
});

describe("setup wizard after owner verification", () => {
  it("advances through template, branch and review, then provisions the workspace", async () => {
    app.state.session = session(true);
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(response(200, { data: { slug: "bina-cendekia", status: "available", available: true, message: "Slug is available" } }))
      .mockResolvedValueOnce(response(201, { data: { tenant: { id: "tenant", name: "Bina Cendekia Foundation", slug: "bina-cendekia", preset: "corporate", lifecycle: "trial", planName: "starter", createdAt: "", updatedAt: "" }, branch: { id: "branch", code: "MAIN", name: "Main Branch", status: "active", timeZone: "Asia/Jakarta", address: "" } } }));
    vi.stubGlobal("fetch", fetch);
    const user = await renderSetup();

    const owner = screen.getByLabelText(/^Owner email/);
    expect(owner).toHaveValue("owner@example.org");
    expect(owner).toHaveAttribute("readonly");

    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(screen.getByLabelText(/^Organization name/)).toHaveAttribute("aria-invalid", "true");
    await waitFor(() => expect(screen.getByLabelText(/^Organization name/)).toHaveFocus());

    await user.type(screen.getByLabelText(/^Organization name/), "Bina Cendekia Foundation");
    await user.click(screen.getByRole("button", { name: "Continue" }));
    const school = await screen.findByRole("button", { name: /^School/ });
    await user.click(screen.getByRole("button", { name: "Continue" }));
    await waitFor(() => expect(school).toHaveFocus());
    expect(screen.getByText("Choose a template.")).toBeVisible();

    await user.click(school);
    await user.click(screen.getByRole("button", { name: "Continue" }));
    expect(await screen.findByLabelText(/^Branch name/)).toBeVisible();

    await user.type(screen.getByLabelText(/^Branch name/), "Main Branch");
    await user.type(screen.getByLabelText(/^Workspace slug/), "Bina Cendekia");
    await user.click(screen.getByRole("button", { name: "Check" }));
    expect(screen.getByLabelText(/^Workspace slug/)).toHaveAttribute("aria-invalid", "true");
    expect(fetch).not.toHaveBeenCalled();

    await user.clear(screen.getByLabelText(/^Workspace slug/));
    await user.type(screen.getByLabelText(/^Workspace slug/), "bina-cendekia");
    await user.click(screen.getByRole("button", { name: "Check" }));
    expect(await screen.findByText("Slug is available")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Continue" }));

    expect(screen.getByText("Bina Cendekia Foundation")).toBeVisible();
    expect(screen.getByText("Main Branch")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Create workspace" }));
    expect(await screen.findByRole("heading", { name: "Workspace created" })).toBeVisible();
    expect(String(fetch.mock.calls[1]?.[0])).toMatch(/\/tenants\/provision$/);
    expect(window.sessionStorage.getItem("lms.setup.organization")).toBeNull();
  });

  it("blocks workspace creation visibly when the session cannot create one", async () => {
    app.state.session = session(false);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(response(200, { data: { status: "sent_generic" } })));
    const user = await renderSetup();
    expect(screen.getByRole("heading", { name: "Verify your email" })).toBeVisible();
    expect(screen.queryByRole("button", { name: "Create owner account" })).not.toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: /^Account email/ })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Request a verification code" }));
    expect(await screen.findByText("Request received. Check your inbox and spam folder.")).toBeVisible();
    expect(screen.getByLabelText(/^Email verification code/)).toBeVisible();
  });
});
