import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { expect, type APIRequestContext, type APIResponse } from "@playwright/test";
import { requireCredentials, requireLocalTestURL, verifiedOwner } from "./verified-owners";

export const LANDING = "/account/workspaces";

export function expectStatus(response: APIResponse, status: number) {
  expect(response.status(), `${response.url()} returned ${response.status()}`).toBe(status);
}

export function apiBase() {
  return requireLocalTestURL(process.env.PW_API_BASE_URL ?? "http://127.0.0.1:8080/api/v1");
}

export async function signIn(request: APIRequestContext, email: string, password: string) {
  const response = await request.post(`${apiBase()}/auth/sign-in`, { data: { email, password } });
  expectStatus(response, 200);
  const { data }: { data: { token: string } } = await response.json();
  return { Authorization: `Bearer ${data.token}` };
}

export async function provisionWorkspace(
  request: APIRequestContext,
  headers: Record<string, string>,
  slug: string,
  name: string,
) {
  const { email } = requireCredentials(verifiedOwner);
  expectStatus(await request.post(`${apiBase()}/tenants/provision`, {
    headers,
    data: { organizationName: name, slug, preset: "school", ownerEmail: email, branchName: "Main" },
  }), 201);
}

export async function inboxCode(directory: string, email: string, purpose: "email_verification" | "password_reset") {
  const hash = createHash("sha256").update(`${email.toLowerCase()}\n${purpose}`).digest("hex");
  const file = join(directory, `${hash}.json`);
  for (let attempt = 0; attempt < 60; attempt += 1) {
    try {
      const { token } = JSON.parse(await readFile(file, "utf8")) as { token?: string };
      if (token) return token;
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
    }
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  throw new Error(`No verification code arrived for ${email} in ${directory}`);
}
