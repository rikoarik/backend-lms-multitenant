import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { AppProviders } from "@/lib/api/context";
import { PortError } from "@/lib/api/errors";
import type { SchoolAttendancePayload } from "@/lib/api/types";
import { I18nProvider } from "@/lib/i18n/provider";
import { createDemoRuntime } from "@/mocks/adapter";
import { SchoolAttendanceScreen } from "./screens";

vi.mock("next/navigation", () => ({ useParams: () => ({ slug: "nusantara" }) }));

const runtime = () => createDemoRuntime();

async function asAdmin() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_rani");
  return ports;
}

async function asTeacher() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_sari");
  return ports;
}

describe("FE10 school access and configuration", () => {
  it("allows an administrator and denies a learner", async () => {
    const admin = await asAdmin();
    const academic = await admin.data.get("SC-01");
    expect(academic.classes.length).toBeGreaterThan(0);
    expect(academic.terms.some((term) => term.state === "active")).toBe(true);

    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_dimas");
    await expect(ports.data.get("SC-01")).rejects.toMatchObject({ code: "denied" });
  });

  it("keeps promotion rules and GPA scale in configuration", async () => {
    const admin = await asAdmin();
    const academic = await admin.data.get("SC-01");
    expect(academic.rules.join(" ")).toMatch(/configuration/i);
    expect(academic.policy).toMatch(/does not compute promotion/i);

    const grades = await admin.data.get("HE-03");
    expect(grades.scale.length).toBeGreaterThan(0);
    expect(grades.notes.join(" ")).toMatch(/never hardcodes a GPA formula/i);
  });
});

describe("FE10 attendance and report cards", () => {
  it("requires a reason for an attendance correction", async () => {
    const ports = await asTeacher();
    const missing = await ports.actions.correctSchoolAttendance({
      classId: "cls_7a",
      learnerId: "att_3",
      state: "present",
      reason: "",
    });
    expect(missing.status).toBe("validation_error");
    expect(missing.status === "validation_error" && missing.fields).toContain("reason");

    const recorded = await ports.actions.correctSchoolAttendance({
      classId: "cls_7a",
      learnerId: "att_3",
      state: "late",
      reason: "Transport disruption on the way to school",
    });
    expect(recorded.status).toBe("recorded");

    const after = await ports.data.get("SC-03");
    expect(after.rows.find((row) => row.id === "att_3")?.note).toMatch(/Transport disruption/);
  });

  it("blocks publishing an ungraded card and publishes a completed one", async () => {
    const ports = await asTeacher();
    const cards = await ports.data.get("SC-04");
    const blocked = await ports.actions.publishReportCard({
      termId: cards.termId,
      learnerId: "rc_3",
      reason: "Term close approved by the principal",
    });
    expect(blocked.status).toBe("blocked");
    expect(blocked.status === "blocked" && blocked.message).toMatch(/ungraded/i);

    const published = await ports.actions.publishReportCard({
      termId: cards.termId,
      learnerId: "rc_1",
      reason: "Term close approved by the principal",
    });
    expect(published.status).toBe("published");
  });
});

describe("SC-03 live register recovery", () => {
  async function chooseOption(user: ReturnType<typeof userEvent.setup>, label: string, option: string) {
    const descriptor = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "scrollIntoView");
    Object.defineProperty(HTMLElement.prototype, "scrollIntoView", { configurable: true, value: vi.fn() });
    try {
      await user.click(await screen.findByLabelText(label, { exact: true }));
      await user.click(screen.getByRole("option", { name: option }));
    } finally {
      if (descriptor) Object.defineProperty(HTMLElement.prototype, "scrollIntoView", descriptor);
      else Reflect.deleteProperty(HTMLElement.prototype, "scrollIntoView");
    }
  }

  async function setup() {
    const { ports } = runtime();
    const session = await ports.demo?.switchIdentity("u_rani");
    const demo = await ports.data.get("SC-03");
    const register: SchoolAttendancePayload = {
      ...demo,
      date: "2026-12-01",
      manualEntry: { learners: [{ id: "ada", name: "Ada Learner" }], canRecord: true },
    };
    const read = vi.spyOn(ports.data, "get");
    const save = vi.spyOn(ports.actions, "correctSchoolAttendance");
    const user = userEvent.setup();
    const show = (locale: "en" | "id" = "en") => render(
      <I18nProvider initialLocale={locale}>
        <AppProviders initialSession={session} runtime={{ demo: false, ports }}>
          <SchoolAttendanceScreen />
        </AppProviders>
      </I18nProvider>,
    );
    return { register, read, save, user, show };
  }

  it("retries the failed date but can return to the last loaded pair without reusing stale data", async () => {
    const { register, read, save, user, show } = await setup();
    const failedDate = "2026-12-02";
    const error = new PortError("offline", "Register connection failed.");
    let completeRecovery: (value: SchoolAttendancePayload) => void = () => undefined;
    const recovery = new Promise<SchoolAttendancePayload>((resolve) => { completeRecovery = resolve; });
    read.mockResolvedValueOnce(register)
      .mockRejectedValueOnce(error)
      .mockRejectedValueOnce(error)
      .mockReturnValueOnce(recovery);
    show();

    const date = await screen.findByLabelText("Attendance date");
    await chooseOption(user, "Learner", "Ada Learner");
    const record = () => screen.queryByRole("button", { name: "Record attendance" });
    expect(record()).toBeEnabled();
    fireEvent.change(date, { target: { value: failedDate } });
    expect(record()).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "View date" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Register connection failed.");
    expect(record()).not.toBeInTheDocument();
    expect(screen.queryByText(`${register.classLabel} · ${register.date}`)).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Try again" }));
    const back = await screen.findByRole("button", { name: "Return to last loaded register" });
    expect(read).toHaveBeenNthCalledWith(3, "SC-03", {
      tenantSlug: "nusantara", id: register.classId, filter: failedDate,
    });
    back.focus();
    await user.keyboard("{Enter}");
    expect(screen.getByText("Loading attendance")).toBeInTheDocument();
    expect(record()).not.toBeInTheDocument();
    expect(read).toHaveBeenNthCalledWith(4, "SC-03", {
      tenantSlug: "nusantara", id: register.classId, filter: register.date,
    });

    completeRecovery({ ...register, manualEntry: { learners: [], canRecord: true } });
    expect(await screen.findByLabelText("Attendance date")).toHaveValue(register.date);
    expect(screen.getByLabelText("Learner", { exact: true })).toBeDisabled();
    expect(record()).toBeDisabled();
    expect(save).not.toHaveBeenCalled();
  });

  it("offers no return on the initial failure and localizes the control once a class has loaded", async () => {
    const { register, read, user, show } = await setup();
    const otherClass = { id: "other-class", label: "Other class" };
    read.mockRejectedValueOnce(new PortError("offline", "Initial register failed."))
      .mockResolvedValueOnce({ ...register, classOptions: [...(register.classOptions ?? []), otherClass] })
      .mockRejectedValueOnce(new PortError("not_found", "Other class is no longer available."))
      .mockResolvedValueOnce(register);
    show("id");

    expect(await screen.findByRole("alert")).toHaveTextContent("Initial register failed.");
    const backLabel = "Kembali ke daftar absensi terakhir";
    expect(screen.queryByRole("button", { name: backLabel })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Coba lagi" }));
    await chooseOption(user, "Kelas", otherClass.label);
    expect(await screen.findByRole("alert")).toHaveTextContent("Other class is no longer available.");
    await user.click(screen.getByRole("button", { name: backLabel }));
    await waitFor(() => expect(read).toHaveBeenNthCalledWith(4, "SC-03", {
      tenantSlug: "nusantara", id: register.classId, filter: register.date,
    }));
    expect(await screen.findByLabelText("Tanggal absensi")).toHaveValue(register.date);
    expect(screen.getByLabelText("Kelas", { exact: true })).toHaveTextContent(register.classLabel);
    const record = screen.getByRole("button", { name: "Catat absensi" });
    expect(record).toBeDisabled();
    await chooseOption(user, "Pembelajar", "Ada Learner");
    expect(record).toBeEnabled();
  });
});

describe("FE10 guardian scope", () => {
  it("keeps a guardian to the linked child only", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_nadia");
    const portal = await ports.data.get("SC-07");
    expect(portal.child?.name).toBe("Dimas Aryo");
    const serialised = JSON.stringify(portal);
    expect(serialised).not.toContain("Eka Putri");
    // The guardian cannot reach the school admin surfaces.
    await expect(ports.data.get("SC-05")).rejects.toMatchObject({ code: "denied" });
  });

  it("requires a reason to revoke a guardian link", async () => {
    const ports = await asAdmin();
    const missing = await ports.actions.revokeGuardianLink({ linkId: "gl_1", reason: "" });
    expect(missing.status).toBe("validation_error");

    const recorded = await ports.actions.revokeGuardianLink({
      linkId: "gl_1",
      reason: "Guardian requested removal after a household change",
    });
    expect(recorded.status).toBe("recorded");
    const after = await ports.data.get("SC-05");
    expect(after.links.find((link) => link.id === "gl_1")?.state).toBe("revoked");
  });
});

describe("FE10 higher education grades", () => {
  it("derives the offering id from the payload, not a constant, and validates it", async () => {
    const ports = await asTeacher();
    const grades = await ports.data.get("HE-03");
    expect(grades.offeringOptions?.length).toBeGreaterThan(0);
    expect(grades.offeringId).toBe(grades.offeringOptions?.[0]?.id);
    const wrong = await ports.actions.lockHeGrades({ offeringId: "sec_unknown", reason: "Semester close after moderation" });
    expect(wrong.status).toBe("blocked");
    expect(wrong.message).toMatch(/not in your scope/i);
    const ungraded = await ports.actions.lockHeGrades({ offeringId: grades.offeringId, reason: "Semester close after moderation" });
    expect(ungraded.status).toBe("blocked");
    expect(ungraded.message).toMatch(/needs a score/i);
  });

  it("denies a learner the grade report", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_dimas");
    await expect(ports.data.get("HE-03")).rejects.toMatchObject({ code: "denied" });
    await expect(ports.actions.lockHeGrades({ offeringId: "sec_cs101_a", reason: "Not allowed here" })).rejects.toMatchObject({
      code: "denied",
    });
  });
});
describe("FE10 correction history and guardian revocation", () => {
  it("keeps every correction and follows the latest state", async () => {
    const ports = await asTeacher();
    await ports.actions.correctSchoolAttendance({
      classId: "cls_7a",
      learnerId: "att_3",
      state: "late",
      reason: "Transport disruption on the way to school",
    });
    await ports.actions.correctSchoolAttendance({
      classId: "cls_7a",
      learnerId: "att_3",
      state: "excused",
      reason: "Medical appointment note received",
    });
    const attendance = await ports.data.get("SC-03");
    const row = attendance.rows.find((entry) => entry.id === "att_3");
    expect(row?.state).toBe("excused");
    expect(row?.stateLabel).toBe("Excused");
    expect(row?.note).toContain("2 corrections");
    expect(row?.note).toContain("Medical appointment");
    expect(attendance.counts.excused).toBeGreaterThanOrEqual(2);
  });

  it("revoking a guardian link removes portal access immediately", async () => {
    const ports = await asAdmin();
    const revoked = await ports.actions.revokeGuardianLink({ linkId: "gl_1", reason: "Consent withdrawn by the guardian" });
    expect(revoked.status).toBe("recorded");

    await ports.demo?.switchIdentity("u_nadia");
    const portal = await ports.data.get("SC-07");
    expect(portal.child).toBeNull();
    expect(portal.results).toEqual([]);
    expect(portal.attendance.present).toBe(0);
  });
});

describe("FE10 tenant isolation", () => {
  it("never returns one workspace's school records in another", async () => {
    const ports = await asTeacher(); // Sari is an instructor in Nusantara and Aurora
    const before = await ports.data.get("SC-03");
    expect(before.rows.length).toBeGreaterThan(0);
    await ports.actions.correctSchoolAttendance({
      classId: before.classId,
      learnerId: "att_3",
      state: "late",
      reason: "Transport disruption on the way to school",
    });

    await ports.session.switchTenant("t_aurora");
    const after = await ports.data.get("SC-03");
    expect(after.scope.tenantName).toContain("Aurora");
    expect(after.rows).toEqual([]);
  });
});

describe("FE10 report card copy and scoped identifiers", () => {
  it("keeps per-row publish state: rc_1/rc_2 publishable, rc_3 blocked while ungraded", async () => {
    const ports = await asTeacher();
    const cards = await ports.data.get("SC-04");
    const publishable = cards.rows.filter((row) => !row.missing);
    const blocked = cards.rows.filter((row) => row.missing);
    expect(publishable.map((row) => row.learnerId)).toEqual(
      expect.arrayContaining(["rc_1", "rc_2"]),
    );
    expect(blocked.map((row) => row.learnerId)).toEqual(["rc_3"]);
    // The global reason names the blocked card only; it must not claim rc_1/rc_2 are blocked.
    expect(cards.publish.disabledReason).toMatch(/Eka Putri/);
    expect(cards.publish.disabledReason).not.toMatch(/Dimas Aryo|Citra Dewi/);
  });

  it("derives class and term ids from builder payloads, never a single constant", async () => {
    const ports = await asAdmin();
    const attendance = await ports.data.get("SC-03");
    const academic = await ports.data.get("SC-01");
    expect(attendance.classOptions?.length).toBeGreaterThan(0);
    expect(attendance.classId).toBe(attendance.classOptions?.[0]?.id);
    expect(academic.classes.map((entry) => entry.id)).toContain(attendance.classId);

    const cards = await ports.data.get("SC-04");
    expect(cards.termOptions?.length).toBeGreaterThan(0);
    expect(cards.termId).toBe(cards.termOptions?.[0]?.id);
    const wrongClass = await ports.actions.correctSchoolAttendance({
      classId: "cls_unknown",
      learnerId: "att_3",
      state: "late",
      reason: "Transport disruption on the way to school",
    });
    expect(wrongClass.status).toBe("blocked");
  });
});

describe("FE10 branch scope notice", () => {
  it("announces organization-wide rows in both single and all scopes", async () => {
    const ports = await asAdmin();
    const all = await ports.data.get("SC-03");
    expect(all.scope.scopeNotice).toMatch(/organization-wide|not branch-attributed/i);

    await ports.session.switchBranch("b_jkt");
    const single = await ports.data.get("SC-03");
    expect(single.scope.branchScope).toBe("single");
    expect(single.scope.scopeNotice).toMatch(/branch filter|organization-wide/i);
    // Honest notice instead of fabricated narrowing: counts and rows are unchanged.
    expect(single.rows).toEqual(all.rows);
    expect(single.counts).toEqual(all.counts);
  });
});
