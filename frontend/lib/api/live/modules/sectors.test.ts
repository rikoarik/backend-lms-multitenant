import { afterEach, describe, expect, it, vi } from "vitest";

/**
 * Live adapter tests for School + Higher Education.
 *
 * These tests import the *live* modules directly (never the demo runtime) and
 * stub `fetch` with payloads copied from the Go handler contracts. They prove
 * three things per screen:
 *  1. the adapter calls the documented API path (and method);
 *  2. the mapped view model carries the server's values;
 *  3. a field the API did not send is rendered as a dash or an honest note,
 *     never as an invented record.
 */

const TOKEN = "test-token";

interface Route {
  method?: "GET" | "POST";
  match: (path: string, search: URLSearchParams) => boolean;
  body: unknown;
  status?: number;
}

interface Call {
  method: string;
  path: string;
  search: string;
  body: string | null;
}

function stubApi(routes: Route[]) {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://api.test");
    const method = (init?.method ?? "GET").toUpperCase();
    calls.push({
      method,
      path: url.pathname,
      search: url.search,
      body: typeof init?.body === "string" ? init.body : null,
    });
    const route = routes.find(
      (candidate) => (candidate.method ?? "GET") === method && candidate.match(url.pathname, url.searchParams),
    );
    if (!route) {
      return new Response(JSON.stringify({ error: { code: "not_found", message: "no stub" } }), {
        status: 404,
      });
    }
    const status = route.status ?? 200;
    const payload = status >= 400 ? route.body : { data: route.body };
    return new Response(JSON.stringify(payload), { status });
  });
  return calls;
}

const ME = {
  user: { id: "u1", email: "owner@school.test", displayName: "Sari Wulandari", emailVerified: true },
  workspace: { activeTenantId: "t1", activeBranchId: "", mode: "manage" },
};

const WORKSPACES = {
  memberships: [
    {
      tenantId: "t1",
      tenantName: "SMA Nusantara",
      slug: "sma-nusantara",
      preset: "school",
      lifecycle: "active",
      planName: "Growth",
      role: "owner",
      modes: ["manage", "teach", "learn"],
      modules: ["school"],
      unreadNotifications: 0,
      joinedAt: "2026-01-01T00:00:00Z",
    },
  ],
  invitations: [],
  canCreate: true,
};

const BRANCHES = {
  tenantSlug: "sma-nusantara",
  branches: [{ id: "b1", code: "MAIN", name: "Main Campus", status: "active", timeZone: "Asia/Jakarta", address: "" }],
};

const ACADEMIC = {
  scope: {
    tenantName: "SMA Nusantara",
    slug: "sma-nusantara",
    preset: "school",
    lifecycle: "active",
    role: "owner",
  },
  years: [
    {
      id: "y1",
      name: "Academic year 2026/2027",
      startsAt: "2026-07-13",
      endsAt: "2027-06-18",
      state: "active",
      gradingScale: [{ min: 90, label: "A" }],
    },
  ],
  terms: [
    {
      id: "term1",
      academicYearId: "y1",
      name: "Term 1",
      sequence: 1,
      startsAt: "2026-07-13",
      endsAt: "2026-12-18",
      state: "active",
      gradingScale: [],
    },
  ],
  classes: [
    {
      id: "cls1",
      termId: "term1",
      name: "Grade 7A",
      homeroomTeacher: "Bagus Hartono",
      room: "204",
      capacity: 32,
      learnerCount: 28,
      subjects: [{ name: "Mathematics" }, { name: "Science" }],
    },
    {
      id: "cls2",
      termId: "term1",
      name: "Grade 8B",
      homeroomTeacher: "",
      room: "",
      capacity: 30,
      learnerCount: 30,
      subjects: [],
    },
  ],
};

const CLASS = {
  id: "cls1",
  termId: "term1",
  name: "Grade 7A",
  homeroomTeacher: "Bagus Hartono",
  room: "204",
  capacity: 32,
  learnerCount: 3,
  subjects: [{ name: "Mathematics" }],
};

const ROSTER = {
  class: CLASS,
  members: [
    { userId: "u1", displayName: "Dimas Aryo", email: "dimas@school.test", role: "learner", state: "active" },
    { userId: "u2", displayName: "Citra Dewi", email: "", role: "learner", state: "transferred" },
    { userId: "u3", displayName: "Bagus Hartono", email: "bagus@school.test", role: "instructor", state: "active" },
  ],
};

const SUMMARY = { present: 1, absent: 0, late: 1, excused: 0, total: 2 };

const ATTENDANCE = {
  class: CLASS,
  date: "2026-12-07",
  records: [
    {
      id: "att1",
      classId: "cls1",
      learnerUserId: "u1",
      learnerName: "Dimas Aryo",
      sessionDate: "2026-12-07",
      state: "present",
      source: "manual",
      minutes: 0,
      correctionReason: "",
    },
    {
      id: "att2",
      classId: "cls1",
      learnerUserId: "u2",
      learnerName: "Citra Dewi",
      sessionDate: "2026-12-07",
      state: "late",
      source: "manual",
      minutes: 10,
      correctionReason: "Transport disruption on the way",
    },
  ],
  roster: [...ROSTER.members, { userId: "u4", displayName: "Eligible learner", email: "", role: "learner", state: "active" }],
  summary: SUMMARY,
  canRecord: true,
};

const REPORT_CARDS = {
  term: ACADEMIC.terms[0],
  cards: [
    {
      learnerId: "u1",
      learnerName: "Dimas Aryo",
      class: "Grade 7A",
      state: "published",
      revision: 2,
      subjects: [{ subject: "Mathematics", scorePercent: 88, grade: "A" }],
      attendance: SUMMARY,
      average: 88,
      publishedAt: "2026-12-01T00:00:00Z",
      computedAt: "2026-12-01T00:00:00Z",
    },
    {
      learnerId: "u2",
      learnerName: "Citra Dewi",
      class: "Grade 7A",
      state: "draft",
      revision: 1,
      subjects: [{ subject: "Mathematics", grade: "" }],
      attendance: SUMMARY,
      computedAt: "2026-12-01T00:00:00Z",
    },
  ],
};

const GUARDIANS = {
  policy: "school_guardian_access",
  guardians: [
    {
      id: "g1",
      guardianUserId: "gu1",
      guardianName: "Nadia Aryo",
      learnerUserId: "u1",
      learnerName: "Dimas Aryo",
      relationship: "mother",
      state: "verified",
      consentState: "granted",
      consentPolicy: "school_guardian_access",
      verifiedAt: "2026-07-01T00:00:00Z",
      createdAt: "2026-07-01T00:00:00Z",
    },
    {
      id: "g2",
      guardianUserId: "gu2",
      guardianName: "Budi Santoso",
      learnerUserId: "u2",
      learnerName: "Citra Dewi",
      relationship: "",
      state: "pending",
      consentState: "pending",
      consentPolicy: "school_guardian_access",
      createdAt: "2026-07-02T00:00:00Z",
    },
  ],
};

const PORTAL = {
  policy: "school_guardian_access",
  children: [
    {
      learnerId: "u1",
      learnerName: "Dimas Aryo",
      class: "Grade 7A",
      term: "Term 1",
      attendance: { present: 18, absent: 1, late: 2, excused: 1, total: 22 },
      results: [
        { subject: "Mathematics", scorePercent: 88, grade: "A" },
        { subject: "Science", grade: "" },
      ],
      consent: "granted",
    },
  ],
  tuitionReady: false,
  tuitionState: "unavailable",
  outstandingMinor: 0,
  currency: "",
};

const HE_ACADEMIC = {
  scope: {
    tenantName: "SMA Nusantara",
    slug: "sma-nusantara",
    preset: "school",
    lifecycle: "active",
    role: "owner",
  },
  programs: [
    {
      id: "p1",
      code: "CS",
      name: "Computer Science",
      degreeLevel: "bachelor",
      totalCredits: 144,
      semesterCount: 8,
      state: "active",
    },
  ],
  semesters: [
    {
      id: "s1",
      programId: "p1",
      code: "2026-1",
      name: "Semester 1 2026",
      startsAt: "2026-09-01",
      endsAt: "2027-01-15",
      maxSks: 24,
      gradingScale: [{ min: 85, label: "A" }],
      state: "open",
      reopenedReason: "",
    },
  ] as const,
};

const CURRICULUM = {
  programId: "p1",
  curriculum: [
    {
      id: "c1",
      programId: "p1",
      code: "CS101",
      title: "Programming Foundations",
      sks: 4,
      semesterIndex: 1,
      prerequisite: "",
      required: true,
    },
  ],
};

const OFFERINGS = {
  semesterId: "s1",
  offerings: [
    {
      id: "o1",
      semesterId: "s1",
      programId: "p1",
      code: "CS101-A",
      title: "Programming Foundations",
      sks: 4,
      capacity: 40,
      state: "open",
    },
  ],
};

const KHS = {
  semester: HE_ACADEMIC.semesters[0],
  learnerId: "u2",
  learnerName: "Dimas Aryo",
  state: "computed",
  totalSks: 8,
  measured: 1,
  results: [
    { offeringId: "o1", code: "CS101", title: "Programming Foundations", sks: 4, scorePercent: 88, grade: "A" },
    { offeringId: "o2", code: "CS102", title: "Data Structures", sks: 4, grade: "" },
  ],
};

const MEMBERS = {
  tenantSlug: "sma-nusantara",
  members: [
    {
      id: "m1", userId: "u1", email: "owner@school.test", displayName: "Sari Wulandari", role: "owner",
      status: "active", createdAt: "2026-01-01T00:00:00Z",
    },
    {
      id: "m2", userId: "u2", email: "dimas@school.test", displayName: "Dimas Aryo", role: "learner",
      status: "active", createdAt: "2026-01-02T00:00:00Z",
    },
  ],
};

function sessionRoutes(extra: Route[] = []): Route[] {
  return [
    { match: (p) => p.endsWith("/auth/me"), body: ME },
    { match: (p) => p.endsWith("/account/workspaces"), body: WORKSPACES },
    { match: (p) => p.includes("/branches"), body: BRANCHES },
    ...extra,
  ];
}

const academicRoute: Route = { match: (p) => p.endsWith("/school/academic"), body: ACADEMIC };

afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  vi.resetModules();
});

describe("live adapter — school academic (SC-01)", () => {
  it("calls the documented path and maps only server values", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([academicRoute]));

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["SC-01"]!();

    expect(calls.some((call) => call.path.endsWith("/tenants/sma-nusantara/school/academic"))).toBe(true);
    expect(payload.yearLabel).toBe("Academic year 2026/2027");
    expect(payload.terms).toHaveLength(1);
    expect(payload.terms[0]?.name).toBe("Term 1");
    expect(payload.terms[0]?.state).toBe("active");
    expect(payload.classes[0]?.homeroomTeacher).toBe("Bagus Hartono");
    expect(payload.classes[0]?.subjects).toEqual(["Mathematics", "Science"]);
    expect(payload.table.rows).toHaveLength(1);
    expect(payload.scope.slug).toBe("sma-nusantara");
    expect(payload.scope.roleLabel).toBe("Owner");
  });

  it("renders a missing field as a dash instead of inventing one", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([academicRoute]));

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["SC-01"]!();

    // The handler sends "" when no homeroom teacher / room is assigned.
    const unassigned = payload.classes.find((row) => row.id === "cls2");
    expect(unassigned?.homeroomTeacher).toBe("—");
    expect(unassigned?.room).toBe("—");
    expect(unassigned?.subjects).toEqual([]);
  });

  it("fails closed without a session instead of returning a fixture", async () => {
    stubApi(sessionRoutes());
    const { loaders } = await import("@/lib/api/live/modules/sectors");

    await expect(loaders["SC-01"]!()).rejects.toMatchObject({ code: "unavailable" });
  });

  it("surfaces a server denial as a typed error", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/school/academic"),
          body: { error: { code: "forbidden", message: "Module not entitled" } },
          status: 403,
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    await expect(loaders["SC-01"]!()).rejects.toMatchObject({ code: "denied" });
  });
});

describe("live adapter — class roster (SC-02)", () => {
  it("reads the class roster and counts only what the server sent", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        academicRoute,
        { match: (p) => p.endsWith("/school/classes/cls1/roster"), body: ROSTER },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["SC-02"]!();

    expect(calls.some((call) => call.path.endsWith("/school/classes/cls1/roster"))).toBe(true);
    expect(payload.counts.learners).toBe(2);
    expect(payload.counts.teachers).toBe(1);
    expect(payload.counts.transferred).toBe(1);
    expect(payload.members.find((member) => member.id === "u2")?.state).toBe("transferred");
    expect(payload.members.find((member) => member.id === "u2")?.stateLabel).toBe("Transferred");
    expect(payload.members[0]?.classLabel).toBe("Grade 7A");
    expect(payload.table.rows).toHaveLength(3);
  });

  it("does not invent a note when the server sent an empty email", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([academicRoute, { match: (p) => p.endsWith("/roster"), body: ROSTER }]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["SC-02"]!();

    const withoutEmail = payload.members.find((member) => member.id === "u2");
    expect(withoutEmail?.note).toBeUndefined();
  });

  it("maps a server denial to denied, not an empty roster", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        academicRoute,
        {
          match: (p) => p.endsWith("/roster"),
          body: { error: { code: "forbidden", message: "Module not entitled" } },
          status: 403,
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    await expect(loaders["SC-02"]!()).rejects.toMatchObject({ code: "denied" });
  });
});

describe("live adapter — attendance (SC-03)", () => {
  it("lists recorded entries, keeps the correction reason and counts from the summary", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        academicRoute,
        { match: (p) => p.endsWith("/classes/cls1/attendance"), body: ATTENDANCE },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["SC-03"]!();

    expect(calls.some((call) => call.path.endsWith("/classes/cls1/attendance"))).toBe(true);
    expect(payload.classId).toBe("cls1");
    expect(payload.date).toBe("2026-12-07");
    expect(payload.rows).toHaveLength(2);
    expect(payload.rows.find((row) => row.id === "u2")?.note).toBe("Transport disruption on the way");
    expect(payload.counts).toEqual({ present: 1, absent: 0, late: 1, excused: 0 });
    expect(payload.classOptions).toHaveLength(2);
  });

  it("says how many roster members have no record instead of marking them absent", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([academicRoute, { match: (p) => p.endsWith("/attendance"), body: ATTENDANCE }]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["SC-03"]!();

    expect(payload.rows.some((row) => row.id === "u4")).toBe(false);
    expect(payload.manualEntry).toEqual({ canRecord: true, learners: [{ id: "u4", name: "Eligible learner" }] });
    expect(payload.counts.absent).toBe(0);
  });
});

describe("live adapter — report cards (SC-04)", () => {
  it("maps the server card and flags an unmeasured subject as missing", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        academicRoute,
        { match: (p) => p.endsWith("/terms/term1/report-cards"), body: REPORT_CARDS },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["SC-04"]!();

    expect(calls.some((call) => call.path.endsWith("/terms/term1/report-cards"))).toBe(true);
    expect(payload.termLabel).toBe("Term 1");
    expect(payload.rows[0]?.state).toBe("published");
    expect(payload.rows[0]?.version).toBe(2);
    expect(payload.rows[0]?.subjects[0]?.grade).toBe("A");
    expect(payload.rows[1]?.missing).toBe(true);
    // The handler sends "" for an unmeasured grade and no comment field at all.
    expect(payload.rows[1]?.subjects[0]?.grade).toBe("—");
    expect(payload.rows[1]?.subjects[0]?.comment).toBe("—");
    expect(payload.publish.disabledReason).toBeUndefined();
  });
});

describe("live adapter — guardian links (SC-05)", () => {
  it("derives consent from the server state and never invents a relationship", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([{ match: (p) => p.endsWith("/school/guardians"), body: GUARDIANS }]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["SC-05"]!();

    expect(calls.some((call) => call.path.endsWith("/school/guardians"))).toBe(true);
    expect(payload.links[0]?.consent).toBe(true);
    expect(payload.links[0]?.note).toBe("mother");
    expect(payload.links[1]?.consent).toBe(false);
    expect(payload.links[1]?.note).toBeUndefined();
    expect(payload.links[1]?.state).toBe("pending");
    expect(payload.notes.some((note) => note.includes("school_guardian_access"))).toBe(true);
  });

  it("surfaces a 403 as denied rather than an empty link list", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/school/guardians"),
          body: { error: { code: "forbidden", message: "Guardian admin only" } },
          status: 403,
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    await expect(loaders["SC-05"]!()).rejects.toMatchObject({ code: "denied" });
  });
});

describe("live adapter — tuition (SC-06)", () => {
  it("fails closed when the school invoice adapter is not configured", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/school/tuition"),
          body: { error: { code: "unavailable", message: "the commerce invoice adapter is not configured" } },
          status: 503,
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    await expect(loaders["SC-06"]!()).rejects.toMatchObject({
      code: "error",
      message: expect.stringContaining("invoice adapter is not configured"),
    });
  });
});

describe("live adapter — guardian portal (SC-07)", () => {
  it("maps only the linked child and shows no balance when tuition is unavailable", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([{ match: (p) => p.endsWith("/school/guardian-portal"), body: PORTAL }]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["SC-07"]!();

    expect(calls.some((call) => call.path.endsWith("/school/guardian-portal"))).toBe(true);
    expect(payload.child?.name).toBe("Dimas Aryo");
    expect(payload.child?.classLabel).toBe("Grade 7A · Term 1");
    expect(payload.attendance.present).toBe(18);
    expect(payload.results[0]?.published).toBe(true);
    // No released score: withheld, not a fabricated grade.
    expect(payload.results[1]?.published).toBe(false);
    expect(payload.results[1]?.grade).toBe("—");
    // tuitionReady=false: no amount is shown.
    expect(payload.tuition.outstanding.label).toBe("—");
    expect(payload.tuition.stateLabel).toBe("Unavailable");
    expect(payload.notices.some((entry) => entry.title === "Tuition unavailable")).toBe(true);
  });

  it("fails closed without a session", async () => {
    stubApi(sessionRoutes());
    const { loaders } = await import("@/lib/api/live/modules/sectors");
    await expect(loaders["SC-07"]!()).rejects.toMatchObject({ code: "unavailable" });
  });
});

describe("live adapter — HE academic (HE-01)", () => {
  it("reads the program curriculum and maps its credits", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        { match: (p) => p.endsWith("/higher-education/academic/setup"), body: HE_ACADEMIC },
        { match: (p) => p.endsWith("/programs/p1/curriculum"), body: CURRICULUM },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["HE-01"]!();

    expect(calls.some((call) => call.path.endsWith("/programs/p1/curriculum"))).toBe(true);
    expect(payload.semesterLabel).toBe("Semester 1 2026");
    expect(payload.programs[0]?.credits).toBe(144);
    expect(payload.curriculum[0]?.credits).toBe(4);
    // The handler sends "" when there is no prerequisite.
    expect(payload.curriculum[0]?.prerequisite).toBeNull();
    expect(payload.table.rows[0]?.cells.prerequisite?.text).toBe("—");
  });

  it("pairs only a semester of the selected program", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const academic = {
      ...HE_ACADEMIC,
      programs: [
        HE_ACADEMIC.programs[0],
        { ...HE_ACADEMIC.programs[0], id: "p2", code: "IS", name: "Information Systems" },
      ],
      // The tenant-wide list puts another program's open semester first.
      semesters: [
        { ...HE_ACADEMIC.semesters[0], id: "s2", programId: "p2", name: "Semester 1 2027" },
        { ...HE_ACADEMIC.semesters[0], id: "s3", name: "Semester 2 2026", state: "closed" },
      ],
    };
    stubApi(
      sessionRoutes([
        { match: (p) => p.endsWith("/higher-education/academic/setup"), body: academic },
        { match: (p) => p.endsWith("/programs/p1/curriculum"), body: CURRICULUM },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["HE-01"]!();

    // p1 has no open semester, so its closed one stays: p2's open term is not borrowed.
    expect(payload.semesterLabel).toBe("Semester 2 2026");
  });

  it("skips the curriculum read and explains an empty program list", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        {
          match: (p) => p.endsWith("/higher-education/academic/setup"),
          body: { ...HE_ACADEMIC, programs: [], semesters: [] },
        },
      ]),
    );

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["HE-01"]!();

    expect(calls.some((call) => call.path.includes("/curriculum"))).toBe(false);
    expect(payload.programs).toEqual([]);
    expect(payload.curriculum).toEqual([]);
    expect(payload.semesterLabel).toBe("No semester configured for this program");
    expect(payload.notices.some((entry) => entry.title === "No program configured")).toBe(true);
  });

  it("surfaces instructor denial without falling back to the shared empty academic read", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const membership = {
      ...WORKSPACES.memberships[0],
      tenantName: "Universitas Nusantara",
      slug: "universitas-nusantara",
      preset: "higher_ed",
      role: "instructor",
      modes: ["teach"],
    };
    const error = { code: "denied", message: "academic setup requires a workspace owner or admin" };
    const calls = stubApi([
      { match: (p) => p.endsWith("/account/workspaces"), body: { ...WORKSPACES, memberships: [membership] } },
      ...sessionRoutes([
        {
          match: (p) => p.endsWith("/higher-education/academic"),
          body: { ...HE_ACADEMIC, scope: membership, programs: [], semesters: [] },
        },
        { match: (p) => p.endsWith("/higher-education/academic/setup"), status: 403, body: { error } },
      ]),
    ]);

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    await expect(loaders["HE-01"]!()).rejects.toMatchObject(error);
    expect(calls.filter(({ path }) => path.includes("/higher-education/")).map(({ path }) => path)).toEqual([
      `/api/v1/tenants/${membership.slug}/higher-education/academic/setup`,
    ]);
  });
});

describe("live adapter — HE offerings (HE-02)", () => {
  const semester = HE_ACADEMIC.semesters[0];
  const otherSemester = { ...semester, id: "s2", programId: "p2", state: "closed" };
  const academic = {
    ...HE_ACADEMIC,
    programs: [
      ...HE_ACADEMIC.programs,
      { ...HE_ACADEMIC.programs[0], id: "p2", code: "IS", name: "Information Systems" },
    ],
    semesters: [semester, otherSemester],
  };
  const academicRoute: Route = { match: (p) => p.endsWith("/higher-education/academic/setup"), body: academic };
  const higherEdCalls = (calls: Call[]) => calls.filter(({ path }) => path.includes("/higher-education/"));
  const offeringCalls = (calls: Call[]) => calls.filter(({ path }) => path.endsWith("/offerings"));

  it("lists same-named semesters by program without fetching a default section list", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([academicRoute]));
    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["HE-02"]!();

    expect(payload.semesterOptions).toMatchObject([
      { id: "s1", name: semester.name, programName: "Computer Science", state: "open", stateLabel: "Open" },
      { id: "s2", name: semester.name, programName: "Information Systems", state: "closed", stateLabel: "Closed" },
    ]);
    expect(payload.semesterId).toBeUndefined();
    expect(payload.offerings).toEqual([]);
    expect(higherEdCalls(calls).map(({ path, method }) => [method, path])).toEqual([
      ["GET", "/api/v1/tenants/sma-nusantara/higher-education/academic/setup"],
    ]);
  });

  it("returns an empty picker, not an error, when the workspace has no semesters", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([{ ...academicRoute, body: { ...academic, semesters: [] } }]));
    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["HE-02"]!();

    expect(payload.semesterOptions).toEqual([]);
    expect(payload.semesterId).toBeUndefined();
    expect(offeringCalls(calls)).toEqual([]);
  });

  it("surfaces the setup denial before any picker or section read", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([
      {
        match: (p) => p.endsWith("/higher-education/academic/setup"),
        status: 403,
        body: { error: { message: "academic setup requires a workspace owner or admin" } },
      },
      { match: (p) => p.endsWith("/semesters/s1/offerings"), body: OFFERINGS },
    ]));
    const { loaders } = await import("@/lib/api/live/modules/sectors");

    await expect(loaders["HE-02"]!({ id: "s1" })).rejects.toMatchObject({ code: "denied" });
    expect(higherEdCalls(calls).map(({ path }) => path)).toEqual([
      "/api/v1/tenants/sma-nusantara/higher-education/academic/setup",
    ]);
  });

  it("reads only the selected semester and preserves SKS, capacity and all section states", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const offerings = ["draft", "open", "closed"].map((state) => ({
      ...OFFERINGS.offerings[0],
      id: `o-${state}`,
      semesterId: otherSemester.id,
      programId: otherSemester.programId,
      lecturerUserId: "u1",
      state,
    }));
    const calls = stubApi(sessionRoutes([
      academicRoute,
      {
        match: (p) => p.endsWith("/semesters/s2/offerings"),
        body: { semesterId: "s2", offerings },
      },
    ]));
    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["HE-02"]!({ tenantSlug: "sma-nusantara", id: "s2" });

    expect(offeringCalls(calls)).toEqual([{
      path: "/api/v1/tenants/sma-nusantara/higher-education/semesters/s2/offerings",
      method: "GET",
      search: "",
      body: null,
    }]);
    expect(higherEdCalls(calls).map(({ path }) => path)).toEqual([
      "/api/v1/tenants/sma-nusantara/higher-education/academic/setup",
      "/api/v1/tenants/sma-nusantara/higher-education/semesters/s2/offerings",
    ]);
    expect(payload.semesterId).toBe("s2");
    expect(payload.offerings.map((row) => row.state)).toEqual(["draft", "open", "closed"]);
    expect(payload.table.rows.map((row) => row.cells.state?.text)).toEqual(["Draft", "Open", "Closed"]);
    expect(payload.table.rows[0]?.cells.credits?.text).toBe("4");
    expect(payload.table.rows[0]?.cells.capacity?.text).toBe("40");
    expect(payload.table.columns.map((column) => column.key)).toEqual(["section", "credits", "capacity", "state"]);
    for (const row of payload.offerings) {
      expect(row).not.toHaveProperty("lecturer");
      expect(row).not.toHaveProperty("enrolled");
      expect(row).not.toHaveProperty("waitlist");
    }
  });

  it("does not fall back to another semester for an unknown selection", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes([academicRoute]));
    const { loaders } = await import("@/lib/api/live/modules/sectors");
    await expect(loaders["HE-02"]!({ id: "stale" })).rejects.toMatchObject({ code: "not_found" });
    expect(offeringCalls(calls)).toEqual([]);
  });

  it("returns an empty section list for a configured semester with no sections", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([
      academicRoute,
      { match: (p) => p.endsWith("/semesters/s2/offerings"), body: { semesterId: "s2", offerings: [] } },
    ]));
    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["HE-02"]!({ id: "s2" });
    expect(payload.semesterId).toBe("s2");
    expect(payload.table.rows).toEqual([]);
    expect(payload.table.emptyTitle).toBe("No sections");
  });

  it.each([[403, "denied"], [503, "error"]])("maps HTTP %s to %s rather than an empty list", async (status, code) => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes([
      academicRoute,
      {
        match: (p) => p.endsWith("/semesters/s1/offerings"),
        body: { error: { message: "Sections could not be returned" } },
        status,
      },
    ]));
    const { loaders } = await import("@/lib/api/live/modules/sectors");
    await expect(loaders["HE-02"]!({ id: "s1" })).rejects.toMatchObject({ code });
  });
});

describe("live adapter — HE grades (HE-03)", () => {
  const staffRoutes: Route[] = [
    { match: (p) => p.endsWith("/higher-education/academic"), body: HE_ACADEMIC },
    { match: (p) => p.endsWith("/members"), body: MEMBERS },
    { match: (p) => p.endsWith("/semesters/s1/khs"), body: KHS },
  ];

  it("staff reads the listed learner and shows an unmeasured grade as a dash", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes(staffRoutes));

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["HE-03"]!();

    expect(
      calls.some((call) => call.path.endsWith("/semesters/s1/khs") && call.search.includes("learnerId=u2")),
    ).toBe(true);
    expect(payload.offeringLabel).toBe("Semester 1 2026");
    expect(payload.semesterOptions).toEqual([{ id: "s1", label: "Computer Science · Semester 1 2026" }]);
    expect(payload.learnerOptions).toEqual([{ id: "u2", label: "Dimas Aryo" }]);
    expect(payload.selectedLearnerId).toBe("u2");
    expect(payload.table.rows).toHaveLength(2);
    expect(payload.table.rows[0]?.cells.score?.text).toBe("88");
    expect(payload.table.rows[1]?.cells.score?.text).toBe("—");
    expect(payload.table.rows[1]?.cells.grade?.text).toBe("—");
    // The KHS returns min/label only; grade points are never invented.
    expect(payload.scale).toEqual([]);
    expect(payload.notices.some((entry) => entry.title === "Unmeasured results")).toBe(true);
    expect(payload.notes.some((note) => note.includes("not a class list"))).toBe(true);
  });

  it("honours an explicit learner selection for staff", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    stubApi(sessionRoutes(staffRoutes));

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["HE-03"]!({ secondId: "u2" });
    expect(payload.selectedLearnerId).toBe("u2");
  });

  it("a learner reads only their own report through the semester id", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const learnerWorkspaces = {
      ...WORKSPACES,
      memberships: [{ ...WORKSPACES.memberships[0], role: "learner" }],
    };
    const calls = stubApi([
      { match: (p) => p.endsWith("/auth/me"), body: ME },
      { match: (p) => p.endsWith("/account/workspaces"), body: learnerWorkspaces },
      { match: (p) => p.includes("/branches"), body: BRANCHES },
      {
        match: (p) => p.endsWith("/higher-education/academic"),
        status: 403,
        body: { error: { code: "denied", message: "academic setup requires a staff grant" } },
      },
      {
        match: (p) => p.endsWith("/semesters/s1/khs"),
        body: { ...KHS, learnerId: "u1", learnerName: "Sari Wulandari" },
      },
    ]);

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    const payload = await loaders["HE-03"]!({ id: "s1", secondId: "u2" });

    expect(
      calls.some((call) => call.path.endsWith("/semesters/s1/khs") && call.search.includes("learnerId=u1")),
    ).toBe(true);
    expect(calls.some((call) => call.path.endsWith("/members"))).toBe(false);
    expect(payload.semesterOptions).toBeUndefined();
    expect(payload.learnerOptions).toEqual([{ id: "u1", label: "Sari Wulandari" }]);
    expect(payload.selectedLearnerId).toBe("u1");
  });

  it("a learner without a semester id keeps the staff-grant denial", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const learnerWorkspaces = {
      ...WORKSPACES,
      memberships: [{ ...WORKSPACES.memberships[0], role: "learner" }],
    };
    stubApi([
      { match: (p) => p.endsWith("/auth/me"), body: ME },
      { match: (p) => p.endsWith("/account/workspaces"), body: learnerWorkspaces },
      { match: (p) => p.includes("/branches"), body: BRANCHES },
      {
        match: (p) => p.endsWith("/higher-education/academic"),
        status: 403,
        body: { error: { code: "denied", message: "academic setup requires a staff grant" } },
      },
    ]);

    const { loaders } = await import("@/lib/api/live/modules/sectors");
    await expect(loaders["HE-03"]!()).rejects.toMatchObject({
      code: "denied",
      message: "academic setup requires a staff grant",
    });
  });
});

describe("live actions — school", () => {
  const attendanceRecord = {
    ...ATTENDANCE.records[0],
    state: "late",
    correctionReason: "Transport disruption on the way",
  };

  it("posts first entry against the displayed workspace, class and date without a pre-write register read", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        { method: "POST", match: (p) => p.endsWith("/school/attendance"), body: attendanceRecord },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/sectors");
    const result = await actions.correctSchoolAttendance!({
      tenantSlug: "sma-nusantara",
      sessionDate: "2026-12-08",
      classId: "cls1",
      learnerId: "u2",
      state: "late",
      reason: "",
    });

    const post = calls.find((call) => call.method === "POST");
    expect(post?.path).toBe("/api/v1/tenants/sma-nusantara/school/attendance");
    expect(calls.filter((call) => call.path.includes("/school/")).map((call) => call.method)).toEqual(["POST"]);
    expect(JSON.parse(String(post?.body))).toEqual({
      classId: "cls1",
      learnerUserId: "u2",
      sessionDate: "2026-12-08",
      state: "late",
      source: "manual",
    });
    expect(result.status).toBe("recorded");
  });

  it("publishes a report card through the documented path", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        {
          method: "POST",
          match: (p) => p.endsWith("/terms/term1/report-cards/u1/publish"),
          body: REPORT_CARDS.cards[0],
        },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/sectors");
    const result = await actions.publishReportCard!({
      termId: "term1",
      learnerId: "u1",
      reason: "Term close approved by the principal",
    });

    expect(calls.some((call) => call.method === "POST" && call.path.endsWith("/report-cards/u1/publish"))).toBe(
      true,
    );
    expect(result.status).toBe("published");
  });

  it("revokes a guardian link with the reason in the body", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(
      sessionRoutes([
        { method: "POST", match: (p) => p.endsWith("/guardians/g1/revoke"), body: { state: "revoked" } },
      ]),
    );

    const { actions } = await import("@/lib/api/live/modules/sectors");
    const result = await actions.revokeGuardianLink!({
      linkId: "g1",
      reason: "Guardian requested removal after a household change",
    });

    const post = calls.find((call) => call.method === "POST");
    expect(post?.path).toBe("/api/v1/tenants/sma-nusantara/school/guardians/g1/revoke");
    expect(JSON.parse(String(post?.body))).toEqual({
      reason: "Guardian requested removal after a household change",
    });
    expect(result.status).toBe("recorded");
  });

  it("returns blocked for a grade lock because the API has no endpoint", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes());

    const { actions } = await import("@/lib/api/live/modules/sectors");
    const result = await actions.lockHeGrades!({ offeringId: "o1", reason: "Semester close" });

    expect(result.status).toBe("blocked");
    expect(calls.some((call) => call.method === "POST")).toBe(false);
  });

  it("requires a revocation reason locally before posting", async () => {
    window.localStorage.setItem("lms.session.token", TOKEN);
    const calls = stubApi(sessionRoutes());

    const { actions } = await import("@/lib/api/live/modules/sectors");
    const result = await actions.revokeGuardianLink!({ linkId: "g1", reason: "  " });

    expect(result).toMatchObject({ status: "validation_error", fields: ["reason"] });
    expect(calls.some((call) => call.method === "POST")).toBe(false);
  });

  it("blocks every mutation without a session", async () => {
    stubApi(sessionRoutes());
    const { actions } = await import("@/lib/api/live/modules/sectors");

    const result = await actions.revokeGuardianLink!({ linkId: "g1", reason: "No session here" });
    expect(result.status).toBe("blocked");
  });
});
