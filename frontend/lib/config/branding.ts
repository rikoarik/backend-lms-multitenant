/**
 * Tenant branding is validated configuration, not arbitrary CSS.
 * Only an accessible accent override is applied; status semantics are never tenant-colored.
 */

export interface AccentValidation {
  valid: boolean;
  reason?: string;
  foreground: "#FFFFFF" | "#171B20";
}

const HEX = /^#([0-9a-fA-F]{6})$/;
const TEXT_LIGHT = "#FFFFFF";
const TEXT_DARK = "#171B20";

function channel(value: number): number {
  const srgb = value / 255;
  return srgb <= 0.03928 ? srgb / 12.92 : ((srgb + 0.055) / 1.055) ** 2.4;
}

export function relativeLuminance(hex: string): number {
  const match = hex.match(HEX);
  if (!match) return Number.NaN;
  const value = match[1];
  if (!value) return Number.NaN;
  const r = Number.parseInt(value.slice(0, 2), 16);
  const g = Number.parseInt(value.slice(2, 4), 16);
  const b = Number.parseInt(value.slice(4, 6), 16);
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b);
}

export function contrastRatio(a: string, b: string): number {
  const first = relativeLuminance(a);
  const second = relativeLuminance(b);
  if (Number.isNaN(first) || Number.isNaN(second)) return Number.NaN;
  const light = Math.max(first, second);
  const dark = Math.min(first, second);
  return (light + 0.05) / (dark + 0.05);
}

/**
 * Accepts a 6-digit hex accent only when white 14px text reaches 4.5:1 on it.
 * Rejects silently inaccessible tenant values in favour of the platform accent.
 */
export function validateAccent(value: string | null | undefined): AccentValidation {
  if (!value) return { valid: false, reason: "no_accent", foreground: TEXT_LIGHT };
  if (!HEX.test(value)) return { valid: false, reason: "invalid_format", foreground: TEXT_LIGHT };
  const white = contrastRatio(value, TEXT_LIGHT);
  if (white >= 4.5) return { valid: true, foreground: TEXT_LIGHT };
  const dark = contrastRatio(value, TEXT_DARK);
  if (dark >= 4.5) return { valid: true, foreground: TEXT_DARK };
  return { valid: false, reason: "insufficient_contrast", foreground: TEXT_LIGHT };
}
