import { describe, expect, it } from "vitest";
import { createDemoRuntime } from "@/mocks/adapter";

const runtime = () => createDemoRuntime();

async function asInstructor() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_sari");
  return ports;
}

describe("FE04 learning access and branch scope", () => {
  it("denies a learner and allows a branch administrator", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_dimas");
    await expect(ports.data.get("LR-01")).rejects.toMatchObject({ code: "denied" });

    await ports.demo?.switchIdentity("u_tari");
    const catalog = await ports.data.get("LR-01");
    expect(catalog.courses.length).toBeGreaterThan(0);
  });

  it("narrows a branch administrator to their branch without widening the role", async () => {
    const ports = await asInstructor();
    await ports.session.switchBranch("b_jkt");
    const catalog = await ports.data.get("LR-01");
    expect(catalog.scope.branchScope).toBe("single");
    expect(catalog.courses.every((course) => course.branchLabel === "Jakarta Campus")).toBe(true);
    expect(catalog.courses.some((course) => course.id === "c_science")).toBe(false);
  });

  it("keeps tenants isolated", async () => {
    const ports = await asInstructor();
    const nusantara = await ports.data.get("LR-01");
    expect(nusantara.courses.every((course) => !course.id.startsWith("c_aurora"))).toBe(true);
    await ports.session.switchTenant("t_aurora");
    const aurora = await ports.data.get("LR-01");
    expect(aurora.scope.tenantName).toContain("Aurora");
    expect(aurora.courses.some((course) => course.id === "c_algebra")).toBe(false);
  });
});

describe("FE04 course publish rules", () => {
  it("publishes a valid draft, then refuses to republish the immutable version", async () => {
    const ports = await asInstructor();
    const versions = await ports.data.get("LR-03", { id: "c_algebra" });
    const draft = versions.versions.find((version) => !version.immutable);
    expect(draft).toBeTruthy();

    const first = await ports.actions.publishCourseVersion({
      courseId: "c_algebra",
      versionId: draft!.id,
      reason: "Approved content refresh",
      confirm: true,
    });
    expect(first.status).toBe("published");

    const second = await ports.actions.publishCourseVersion({
      courseId: "c_algebra",
      versionId: draft!.id,
      reason: "Approved content refresh",
      confirm: true,
    });
    expect(second.status).toBe("blocked");
  });

  it("refuses publish without confirmation or a reason", async () => {
    const ports = await asInstructor();
    const versions = await ports.data.get("LR-03", { id: "c_algebra" });
    const draft = versions.versions.find((version) => !version.immutable);
    const missingConfirm = await ports.actions.publishCourseVersion({
      courseId: "c_algebra",
      versionId: draft!.id,
      reason: "Approved content refresh",
      confirm: false,
    });
    expect(missingConfirm.status).toBe("validation_error");
    const missingReason = await ports.actions.publishCourseVersion({
      courseId: "c_algebra",
      versionId: draft!.id,
      reason: "",
      confirm: true,
    });
    expect(missingReason.status).toBe("validation_error");
  });

  it("blocks publishing a course with unresolved validation items", async () => {
    const ports = await asInstructor();
    const versions = await ports.data.get("LR-03", { id: "c_science" });
    const draft = versions.versions.find((version) => !version.immutable);
    const result = await ports.actions.publishCourseVersion({
      courseId: "c_science",
      versionId: draft!.id,
      reason: "Attempted publish",
      confirm: true,
    });
    expect(result.status).toBe("validation_error");
  });

  it("requires rubric weights to total exactly 100", async () => {
    const ports = await asInstructor();
    const invalid = await ports.actions.saveAssignment({
      assignmentId: "asg_algebra_report",
      title: "Report",
      instructions: "Write the report.",
      dueAt: "2026-12-20T17:00",
      timezone: "Asia/Jakarta",
      latePolicy: "Late work accepted with a note",
      rubric: [
        { criterion: "Accuracy", weight: 50, levels: ["Proficient", "Developing"] },
        { criterion: "Explanation", weight: 30, levels: ["Proficient", "Developing"] },
        { criterion: "Presentation", weight: 10, levels: ["Proficient", "Developing"] },
      ],
    });
    expect(invalid.status).toBe("validation_error");
    expect(invalid.status === "validation_error" && invalid.fields).toContain("rubric");

    const valid = await ports.actions.saveAssignment({
      assignmentId: "asg_algebra_report",
      title: "Report",
      instructions: "Write the report.",
      dueAt: "2026-12-20T17:00",
      timezone: "Asia/Jakarta",
      latePolicy: "Late work accepted with a note",
      rubric: [
        { criterion: "Accuracy", weight: 50, levels: ["Proficient", "Developing"] },
        { criterion: "Explanation", weight: 30, levels: ["Proficient", "Developing"] },
        { criterion: "Presentation", weight: 20, levels: ["Proficient", "Developing"] },
      ],
    });
    expect(valid.status).toBe("saved");
  });
});

describe("FE04 grading, media and certificates", () => {
  it("requires a reason to change a recorded grade", async () => {
    const ports = await asInstructor();
    const missing = await ports.actions.gradeSubmission({
      submissionId: "sub_001",
      score: 88,
      feedback: "Clear improvement.",
    });
    expect(missing.status).toBe("validation_error");
    expect(missing.status === "validation_error" && missing.fields).toContain("reason");

    const recorded = await ports.actions.gradeSubmission({
      submissionId: "sub_001",
      score: 88,
      feedback: "Clear improvement.",
      reason: "Second review after moderation",
    });
    expect(recorded.status).toBe("recorded");
  });

  it("publishes grades for the selected assessment and flips a cell", async () => {
    const ports = await asInstructor();
    const before = await ports.data.get("LR-10");
    const assessmentId = before.assessments[0]!.id;
    const row = before.rows.find((entry) => {
      const state = entry.cells[assessmentId]?.state;
      return state === "graded" || state === "revised" || state === "submitted";
    });
    expect(row).toBeTruthy();
    const published = await ports.actions.publishGrades({
      assessmentId,
      learnerIds: [row!.id],
      reason: "Released after moderation",
    });
    expect(published.status).toBe("published");
    const after = await ports.data.get("LR-10");
    expect(after.rows.find((entry) => entry.id === row!.id)?.cells[assessmentId]?.state).toBe("published");
    expect(after.summary.published).toBe(before.summary.published + 1);
  });

  it("requires a reason for revoke and never sends an announcement", async () => {
    const ports = await asInstructor();
    const revoke = await ports.actions.enrollMember({
      offeringId: "off_algebra_jkt",
      learnerEmail: "citra@student.example",
      intent: "revoke",
      reason: "",
    });
    expect(revoke.status).toBe("validation_error");

    const announcement = await ports.actions.saveAnnouncement({
      subject: "Week ahead",
      body: "Review the new practice set.",
      audience: "cohort",
    });
    expect(announcement.status).toBe("recorded");
    expect(announcement.message).toMatch(/draft/i);
  });

  it("rejects an unknown course on offering save", async () => {
    const ports = await asInstructor();
    const invalid = await ports.actions.saveOffering({
      courseId: "c_missing",
      mode: "cohort",
      cohort: "X",
      startAt: "2027-01-11T09:00",
      endAt: "2027-03-19T17:00",
      capacity: 10,
      enrollmentPolicy: "Approval required",
      accessDuration: "12 weeks",
      timezone: "Asia/Jakarta",
    });
    expect(invalid.status).toBe("validation_error");
  });

  it("allows a branch administrator to queue media but not issue certificates", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_tari");
    const media = await ports.actions.requestMediaUpload({ fileName: "branch.mp4", sizeMb: 20, kind: "video" });
    expect(media.status).toBe("queued");
    await expect(ports.actions.issueCertificate({ certificateId: "cert_row_2", intent: "issue" })).rejects.toMatchObject({ code: "denied" });
  });

  it("never advances a media asset to ready without a provider", async () => {
    const ports = await asInstructor();
    const queued = await ports.actions.requestMediaUpload({ fileName: "lesson.mp4", sizeMb: 120, kind: "video" });
    expect(queued.status).toBe("queued");
    const media = await ports.data.get("LR-12");
    expect(media.assets.some((asset) => asset.state === "uploading" || asset.state === "processing")).toBe(true);
    expect(media.notes.join(" ")).toMatch(/provider/i);
  });

  it("issues only eligible certificates and requires a revocation reason", async () => {
    const { ports } = runtime();
    await ports.demo?.switchIdentity("u_rani");
    const issued = await ports.actions.issueCertificate({ certificateId: "cert_row_2", intent: "issue" });
    expect(issued.status).toBe("issued");

    const pending = await ports.actions.issueCertificate({ certificateId: "cert_row_3", intent: "issue" });
    expect(pending.status).toBe("blocked");

    const noReason = await ports.actions.issueCertificate({ certificateId: "cert_row_1", intent: "revoke" });
    expect(noReason.status).toBe("validation_error");

    const revoked = await ports.actions.issueCertificate({
      certificateId: "cert_row_1",
      intent: "revoke",
      reason: "Issued against an incomplete completion record",
    });
    expect(revoked.status).toBe("revoked");
  });
});
