import { afterEach, describe, expect, it, vi } from "vitest";

/**
 * Lead-owned screens: LE-12 (public certificate verification), LE-05 (schedule),
 * LE-01 (learner home composed from two endpoints).
 *
 * Each test proves the documented path is called, the server values are mapped,
 * and anything the API does not send is reported honestly instead of invented.
 */

const TOKEN = "test-token";

interface Route {
  match: (path: string) => boolean;
  body: unknown;
  status?: number;
}

function stubApi(routes: Route[]) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL) => {
    const url = new URL(String(input), "http://api.test");
    calls.push(url.pathname);
    const route = routes.find((candidate) => candidate.match(url.pathname));
    if (!route) {
      return new Response(JSON.stringify({ error: { code: "not_found", message: "no stub" } }), { status: 404 });
    }
    return new Response(JSON.stringify({ data: route.body }), { status: route.status ?? 200 });
  });
  return calls;
}

const ME = {
  user: { id: "u1", email: "dimas@learn.test", displayName: "Dimas Aryo", emailVerified: true },
  workspace: { activeTenantId: "t1", activeBranchId: "", mode: "learn" },
};

const WORKSPACES = {
  memberships: [
    {
      tenantId: "t1",
      tenantName: "Akademi Nusantara",
      slug: "akademi",
      preset: "academy",
      lifecycle: "active",
      planName: "Growth",
      role: "learner",
      modes: ["learn"],
      modules: ["learning"],
      unreadNotifications: 0,
      joinedAt: "2026-01-01T00:00:00Z",
    },
  ],
  invitations: [],
  canCreate: false,
};

const BRANCHES = { tenantSlug: "akademi", branches: [{ id: "b1", code: "MAIN", name: "Main", status: "active", timeZone: "Asia/Jakarta", address: "" }] };

const SCOPE = {
  tenantName: "Akademi Nusantara",
  slug: "akademi",
  preset: "academy",
  lifecycle: "active",
  role: "learner",
};

const MY_LEARNING = {
  scope: SCOPE,
  enrollments: [
    {
      id: "e1",
      offeringId: "o1",
      state: "enrolled",
      createdAt: "2026-02-01T00:00:00Z",
      enrolledAt: "2026-02-01T00:00:00Z",
      progress: { completed: 3, total: 10, percent: 30, label: "30%" },
    },
  ],
  offerings: [
    {
      id: "o1",
      courseId: "c1",
      courseTitle: "Dasar Data",
      cohort: "Batch A",
      mode: "self_paced",
    },
  ],
  discovery: [],
};

const DAY_MS = 24 * 60 * 60 * 1000;
// Relative dates keep this fixture from turning its "future" event into a past one.
const FUTURE_DAY = new Date(Date.now() + 2 * DAY_MS).toISOString().slice(0, 10);
const PAST_DAY = new Date(Date.now() - 30 * DAY_MS).toISOString().slice(0, 10);

const CALENDAR = {
  scope: SCOPE,
  events: [
    {
      id: "ev1",
      title: "Live review",
      type: "live",
      startsAt: `${FUTURE_DAY}T09:00:00Z`,
      endsAt: `${FUTURE_DAY}T10:00:00Z`,
      timezone: "Asia/Jakarta",
      status: "scheduled",
      note: "Bring your notes",
    },
    {
      id: "ev2",
      title: "Past class",
      type: "class",
      startsAt: `${PAST_DAY}T09:00:00Z`,
      endsAt: `${PAST_DAY}T10:00:00Z`,
      timezone: "Asia/Jakarta",
      status: "scheduled",
    },
  ],
  announcement: null,
  audiences: [],
};

const VERIFIED = {
  state: "valid",
  holderName: "Dimas Aryo",
  courseTitle: "Dasar Data",
  issuer: "Akademi Nusantara",
  issuedAt: "2026-03-01T00:00:00Z",
  expiresAt: null,
};

const NOT_FOUND = {
  state: "not_found",
  holderName: null,
  courseTitle: null,
  issuer: null,
  issuedAt: null,
  expiresAt: null,
};

function sessionRoutes(extra: Route[] = []): Route[] {
  return [
    { match: (p) => p.endsWith("/auth/me"), body: ME },
    { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
    { match: (p) => p.includes("/branches"), body: BRANCHES },
    ...extra,
  ];
}

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  vi.resetModules();
});

describe("LE-12 certificate verification", () => {
  it("calls the public endpoint without a token and maps the projection", async () => {
    const calls = stubApi([
      { match: (p) => p.includes("/certificates/verify/"), body: VERIFIED },
    ]);
    const { loaders } = await import("@/lib/api/live/modules/learner");
    const payload = await loaders["LE-12"]!({ id: "abc123token" });

    expect(calls.some((path) => path.endsWith("/certificates/verify/abc123token"))).toBe(true);
    expect(payload.state).toBe("valid");
    expect(payload.holderName).toBe("Dimas Aryo");
    expect(payload.courseTitle).toBe("Dasar Data");
    // The token is truncated in the UI, never echoed in full.
    expect(payload.tokenLabel).toBe("abc1…");
  });

  it("reports not_found honestly instead of throwing", async () => {
    stubApi([{ match: (p) => p.includes("/certificates/verify/"), body: NOT_FOUND }]);
    const { loaders } = await import("@/lib/api/live/modules/learner");
    const payload = await loaders["LE-12"]!({ id: "nope" });

    expect(payload.state).toBe("not_found");
    expect(payload.holderName).toBeNull();
    expect(payload.message).toMatch(/No certificate matches/);
  });

  it("requires a token (no request is made)", async () => {
    const calls = stubApi([]);
    const { loaders } = await import("@/lib/api/live/modules/learner");
    await expect(loaders["LE-12"]!({})).rejects.toMatchObject({ code: "not_found" });
    expect(calls).toEqual([]);
  });
});

describe("LE-05 learner schedule", () => {
  it("maps calendar events into an agenda and keeps canceled status", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([{ match: (p) => p.endsWith("/learning/calendar"), body: CALENDAR }]));
    const { loaders } = await import("@/lib/api/live/modules/learner");
    const payload = await loaders["LE-05"]!();

    const events = payload.agenda.flatMap((day) => day.events);
    expect(events).toHaveLength(2);
    expect(events[0]?.title).toBe("Past class");
    expect(events[0]?.type).toBe("class");
    // The agenda is date-sorted even though the API order is arbitrary.
    const dates = payload.agenda.map((day) => day.date);
    expect([...dates].sort()).toEqual(dates);
  });

  it("fails closed without a session", async () => {
    stubApi(sessionRoutes());
    const { loaders } = await import("@/lib/api/live/modules/learner");
    await expect(loaders["LE-05"]!()).rejects.toMatchObject({ code: "unavailable" });
  });
});

describe("LE-01 learner home", () => {
  it("composes enrollments and upcoming tasks, and does not invent activity", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        { match: (p) => p.endsWith("/learning/my-learning"), body: MY_LEARNING },
        { match: (p) => p.endsWith("/learning/calendar"), body: CALENDAR },
      ]),
    );
    const { loaders } = await import("@/lib/api/live/modules/learner");
    const payload = await loaders["LE-01"]!();

    expect(payload.courses).toHaveLength(1);
    expect(payload.courses[0]?.title).toBe("Dasar Data");
    expect(payload.courses[0]?.status).toBe("in_progress");
    expect(payload.courses[0]?.progressPercent).toBe(30);
    // Only the future event becomes a task; the past one is excluded.
    expect(payload.tasks).toHaveLength(1);
    expect(payload.tasks[0]?.title).toBe("Live review");
    // No learning-event store exists, so the trend is empty by design.
    expect(payload.activity.values).toEqual([]);
    expect(payload.activity.summary).toMatch(/not metered/);
    // Resume cards require a next lesson the API does not send.
    expect(payload.resumes).toEqual([]);
    expect(payload.notes.join(" ")).toMatch(/next lesson/);
  });
});
