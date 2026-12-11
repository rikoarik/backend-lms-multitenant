import { describe, expect, it } from "vitest";
import { workspaceReturnPath, workspaceSignInHref } from "./auth-entry";

describe("protected route return intent", () => {
  it.each(["/account/workspaces", "/platform", "/t/my-school/live/sessions/id/lobby"])("keeps %s", (path) => {
    const signIn = new URL(workspaceSignInHref(path), "https://workspace.test");
    expect(signIn.pathname).toBe("/auth/sign-in");
    expect(workspaceReturnPath(signIn.searchParams.get("returnTo") ?? undefined)).toBe(path);
  });

  it.each([
    "https://other.test/account", "//other.test/account", "/auth/sign-in", "/accounting",
    "/account/../auth", "/t/school/%2f%2fother.test", "/platform\\other.test", "/platform\n",
    "/account/workspaces?token=ignored", "/account/profile#private",
  ])("rejects %j", (path) => {
    expect(workspaceReturnPath(path)).toBeUndefined();
  });

  it("rejects more than one return parameter", () => {
    expect(workspaceReturnPath(["/account/profile", "/platform"])).toBeUndefined();
  });
});
