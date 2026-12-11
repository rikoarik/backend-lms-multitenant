import { describe, expect, it } from "vitest";
import { resolveLiveDemoUrl } from "./live-demo";

describe("live demo URL", () => {
  it("only advertises a configured HTTPS sandbox in the live build", () => {
    const sandbox = "https://sandbox.example.org/try";
    expect(resolveLiveDemoUrl(sandbox, false)).toBe(sandbox);
    expect(resolveLiveDemoUrl(sandbox, true)).toBeNull();
  });

  it.each([
    undefined, "/demo", "http://sandbox.example.org", "https://user:pass@sandbox.example.org",
    "https://sandbox.example.org/?token=test", "https://sandbox.example.org/#test",
    "https://sandbox.example.org/?", "https://sandbox.example.org/#",
    "https://localhost/demo", "https://sandbox.local/demo", "https://sandbox.internal/demo",
    "https://127.0.0.1/demo", "https://[::1]/demo",
  ])(
    "does not advertise a missing or invalid launch URL (%s)", (value) => {
      expect(resolveLiveDemoUrl(value, false)).toBeNull();
    },
  );
});
