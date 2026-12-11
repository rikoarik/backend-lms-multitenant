import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { AppProviders } from "@/lib/api/context";
import { PortError } from "@/lib/api/errors";
import type { CorporateGroupsPayload } from "@/lib/api/types";
import { I18nProvider } from "@/lib/i18n/provider";
import { createDemoRuntime } from "@/mocks/adapter";
import { CorporateGroupsScreen } from "./screens";

/**
 * CP-01 live presentation. The demo models employee groups; the live API only
 * has tenant-wide programs and paths, so the screen must switch on `variant`
 * and never show a group, manager or headcount for live data.
 */
function catalogue(demo: CorporateGroupsPayload, programCount = 1): CorporateGroupsPayload {
  const rows = programCount === 0
    ? []
    : [
        {
          id: "p1",
          cells: {
            program: { text: "Safety 2026", sub: "Annual compliance", kind: "strong" as const },
            paths: { text: "2" },
            items: { text: "3" },
            state: { text: "Active", kind: "badge" as const, tone: "success" as const },
          },
        },
      ];
  return {
    ...demo,
    variant: "catalogue",
    groups: [],
    onboarding: [],
    paths: programCount === 0
      ? []
      : [
          {
            id: "path1",
            name: "Induction path",
            programName: "Safety 2026",
            itemCount: 2,
            requiredCount: 2,
            validityDays: 365,
            stateLabel: "Active",
            tone: "success",
          },
        ],
    table: {
      caption: "Training programs",
      columns: [
        { key: "program", label: "Program", priority: "primary" as const },
        { key: "paths", label: "Paths", align: "end" as const },
        { key: "items", label: "Path items", align: "end" as const },
        { key: "state", label: "State" },
      ],
      rows,
      total: rows.length,
      page: 1,
      pageSize: Math.max(rows.length, 1),
      emptyTitle: "No training programs",
      emptyDescription: "An administrator creates a program before paths can be added.",
    },
    scope: {
      ...demo.scope,
      branchScope: "all",
      scopeNotice:
        "Tenant-wide program metadata: programs and paths are not filtered by the active branch.",
    },
  };
}

async function setup() {
  const { ports } = createDemoRuntime();
  const session = await ports.demo?.switchIdentity("u_tika");
  if (!session) throw new Error("expected a demo corporate session");
  const demo = await ports.data.get("CP-01");
  const read = vi.spyOn(ports.data, "get");
  const show = () =>
    render(
      <I18nProvider initialLocale="en">
        <AppProviders initialSession={session} runtime={{ demo: false, ports }}>
          <CorporateGroupsScreen />
        </AppProviders>
      </I18nProvider>,
    );
  return { demo, read, show };
}

describe("CP-01 catalogue screen (live variant)", () => {
  it("shows a loading state before the overview resolves", async () => {
    const { read, show } = await setup();
    read.mockImplementationOnce(() => new Promise(() => {}));
    show();
    expect(screen.getByText("Loading corporate training")).toBeInTheDocument();
  });

  it("renders programs and paths without group, manager or headcount framing", async () => {
    const { demo, read, show } = await setup();
    read.mockResolvedValueOnce(catalogue(demo));
    show();

    expect(
      await screen.findByRole("heading", { level: 1, name: "Groups & onboarding" }),
    ).toBeInTheDocument();
    const table = screen.getByRole("region", { name: "Training programs" });
    expect(table).toHaveTextContent("Safety 2026");
    expect(table).toHaveTextContent("2");
    expect(table).toHaveTextContent("3");
    expect(screen.getByText("Induction path")).toBeInTheDocument();
    expect(screen.getByText(/Safety 2026 · 2 items/)).toBeInTheDocument();
    expect(screen.getByText(/Tenant-wide program metadata/)).toBeInTheDocument();
    expect(screen.queryByText("Headcount")).not.toBeInTheDocument();
    expect(screen.queryByText("Manager")).not.toBeInTheDocument();
  });

  it("shows an explicit empty state for programs and paths", async () => {
    const { demo, read, show } = await setup();
    read.mockResolvedValueOnce(catalogue(demo, 0));
    show();

    expect(await screen.findByText("No training programs")).toBeInTheDocument();
    expect(screen.getByText("No learning paths are configured yet.")).toBeInTheDocument();
  });

  it("shows the error and recovers after a retry", async () => {
    const user = userEvent.setup();
    const { demo, read, show } = await setup();
    read
      .mockRejectedValueOnce(new PortError("offline", "Catalogue connection failed."))
      .mockResolvedValueOnce(catalogue(demo));
    show();

    expect(await screen.findByText("Catalogue connection failed.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("Safety 2026")).toBeInTheDocument();
  });
});
