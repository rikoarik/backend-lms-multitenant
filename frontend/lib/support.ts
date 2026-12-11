/**
 * Public support channel configuration.
 *
 * The WhatsApp number is public business configuration, never a secret, so it is
 * read from a NEXT_PUBLIC build value and validated as E.164 digits. When it is
 * missing or malformed the channel is hidden instead of rendering a dead link.
 */
const RAW_WHATSAPP = (process.env.NEXT_PUBLIC_SUPPORT_WHATSAPP ?? "").replace(/\D/g, "");

/** Digits only, no leading "00" prefix and no plus sign. */
const E164_DIGITS = /^[1-9]\d{7,14}$/;

export const supportWhatsAppNumber: string | null = E164_DIGITS.test(RAW_WHATSAPP)
  ? RAW_WHATSAPP
  : null;

export const SUPPORT_WHATSAPP_AVAILABLE = supportWhatsAppNumber !== null;

/**
 * Window event the product guide listens for, so a page can open the support
 * panel from its own call to action instead of duplicating the panel state.
 */
export const SUPPORT_OPEN_EVENT = "dexskill:support-open";

/**
 * Build a wa.me link. Returns null when no valid number is configured so callers
 * can hide the affordance rather than ship a broken external link.
 */
export function buildWhatsAppUrl(message: string, number = supportWhatsAppNumber): string | null {
  if (!number || !E164_DIGITS.test(number)) return null;
  const text = message.trim();
  const query = text ? `?text=${encodeURIComponent(text)}` : "";
  return `https://wa.me/${number}${query}`;
}
