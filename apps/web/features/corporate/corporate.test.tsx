import { describe, expect, it } from "vitest";
import { createDemoRuntime } from "@/mocks/adapter";

const runtime = () => createDemoRuntime();

async function asCorporate() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_tika");
  return ports;
}

async function asCommunity() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_bima");
  return ports;
}

async function asLearner() {
  const { ports } = runtime();
  await ports.demo?.switchIdentity("u_dimas");
  return ports;
}

describe("FE11 corporate access and compliance", () => {
  it("allows a corporate administrator and denies a learner and another preset", async () => {
    const admin = await asCorporate();
    const groups = await admin.data.get("CP-01");
    expect(groups.groups.length).toBeGreaterThan(0);
    expect(groups.scope.preset).toBe("corporate");

    const learner = await asLearner();
    await expect(learner.data.get("CP-01")).rejects.toMatchObject({ code: "denied" });

    // A community workspace must not serve the corporate module even for its own owner.
    const community = await asCommunity();
    await expect(community.data.get("CP-01")).rejects.toMatchObject({ code: "denied" });
    await expect(admin.data.get("CM-01")).rejects.toMatchObject({ code: "denied" });
  });

  it("records a compliance override without changing the original state or the counts", async () => {
    const ports = await asCorporate();
    const before = await ports.data.get("CP-03");

    const missing = await ports.actions.overrideCompliance({ learnerId: "Eka Putri", reason: "" });
    expect(missing.status).toBe("validation_error");
    expect(missing.status === "validation_error" && missing.fields).toContain("reason");

    const recorded = await ports.actions.overrideCompliance({
      learnerId: "Eka Putri",
      reason: "Manager confirmed equivalent prior training",
    });
    expect(recorded.status).toBe("recorded");
    expect(recorded.message).toMatch(/counts are unchanged/i);

    const matrix = await ports.data.get("CP-03");
    const row = matrix.rows.find((entry) => entry.learnerName === "Eka Putri");
    expect(row?.stateLabel).toMatch(/override/i);
    // The underlying problem stays visible: the override annotates, it does not erase.
    expect(row?.state).toBe("overdue");
    expect(matrix.counts).toEqual(before.counts);
  });

  it("scopes the supervisor dashboard to the team only", async () => {
    const ports = await asCorporate();
    const team = await ports.data.get("CP-04");
    expect(team.team.length).toBeGreaterThan(0);
    expect(team.policy).toMatch(/scoped to your team only/i);
  });
});

describe("FE11 community and moderation", () => {
  it("never returns a ranking before an opt-in exists, for anyone", async () => {
    const ports = await asCommunity();
    const achievements = await ports.data.get("CM-03");
    expect(achievements.optIn.enabled).toBe(false);
    expect(achievements.leaderboard).toEqual([]);
    expect(achievements.optIn.note).toMatch(/no ranking is returned/i);
    expect(achievements.badges.some((badge) => badge.earnedAt === null)).toBe(true);
  });

  it("requires a report category, never hides the post, and reaches the moderation queue", async () => {
    const ports = await asCommunity();
    const feed = await ports.data.get("CM-01");
    expect(feed.posts.length).toBeGreaterThan(0);

    const invalid = await ports.actions.reportCommunityPost({ postId: "post_1", reason: "nonsense" });
    expect(invalid.status).toBe("validation_error");

    const recorded = await ports.actions.reportCommunityPost({ postId: "post_1", reason: "spam" });
    expect(recorded.status).toBe("recorded");
    expect(recorded.message).toMatch(/not hidden automatically/i);

    const after = await ports.data.get("CM-01");
    expect(after.posts.find((post) => post.id === "post_1")?.reported).toBe(true);

    const queue = await ports.data.get("CM-04");
    const reported = queue.items.find((item) => item.postId === "post_1");
    expect(reported?.state).toBe("open");
    expect(reported?.reason).toBe("Spam");
  });

  it("requires a moderation reason and records the decision", async () => {
    const admin = await asCommunity();
    const missing = await admin.actions.decideModerationItem({ itemId: "mod_1", decision: "uphold", reason: "" });
    expect(missing.status).toBe("validation_error");

    const recorded = await admin.actions.decideModerationItem({
      itemId: "mod_1",
      decision: "dismiss",
      reason: "Context cleared by the moderator",
    });
    expect(recorded.status).toBe("recorded");

    const queue = await admin.data.get("CM-04");
    expect(queue.items.find((item) => item.id === "mod_1")?.state).toBe("dismissed");
  });

  it("denies a learner the moderation decision", async () => {
    const learner = await asLearner();
    await expect(
      learner.actions.decideModerationItem({ itemId: "mod_1", decision: "uphold", reason: "Not allowed here" }),
    ).rejects.toMatchObject({ code: "denied" });
  });
});

describe("FE11 community feed stays inside the named space", () => {
  it("returns only posts from the space the header names", async () => {
    const admin = await asCommunity();
    const feed = await admin.data.get("CM-01");
    expect(feed.posts.length).toBeGreaterThan(0);
    expect(feed.posts.every((post) => post.space === feed.spaceLabel)).toBe(true);
    // The fixture still contains an "Operations" post, so this is a real filter, not empty data.
    expect(feed.posts.some((post) => post.id === "post_3")).toBe(false);
  });
});
