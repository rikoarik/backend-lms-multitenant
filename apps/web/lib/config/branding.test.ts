import { describe, expect, it } from "vitest";
import { contrastRatio, relativeLuminance, validateAccent } from "./branding";

describe("tenant branding validation", () => {
  it("accepts the canonical accent with white text", () => {
    const result = validateAccent("#1767C5");
    expect(result.valid).toBe(true);
    expect(result.foreground).toBe("#FFFFFF");
  });

  it("rejects malformed and low-contrast accents", () => {
    expect(validateAccent("blue").valid).toBe(false);
    expect(validateAccent("#F5F6F7").valid).toBe(true);
    expect(validateAccent("#F5F6F7").foreground).toBe("#171B20");
    expect(validateAccent("#777777").valid).toBe(false);
    expect(validateAccent(null).valid).toBe(false);
  });

  it("computes known contrast bounds rather than trusting input", () => {
    expect(contrastRatio("#000000", "#FFFFFF")).toBeCloseTo(21, 0);
    expect(contrastRatio("#FFFFFF", "#FFFFFF")).toBeCloseTo(1, 5);
    expect(Number.isNaN(relativeLuminance("oops"))).toBe(true);
  });
});
