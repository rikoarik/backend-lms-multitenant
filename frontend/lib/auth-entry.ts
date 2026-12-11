export const setupHref = "/onboarding/setup";
export const setupSignInHref = "/auth/sign-in?intent=setup";

const protectedPath = /^\/(?:account|platform|t\/[\w-]+)(?:\/[\w-]+)*\/?$/;

export function workspaceReturnPath(value: string | string[] | undefined): string | undefined {
  if (typeof value !== "string" || value !== value.trim() || !protectedPath.test(value)) return;
  return value;
}

export function workspaceSignInHref(pathname: string): string {
  const returnTo = workspaceReturnPath(pathname);
  return returnTo ? `/auth/sign-in?${new URLSearchParams({ returnTo })}` : "/auth/sign-in";
}
