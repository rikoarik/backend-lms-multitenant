import { describe, expect, it } from "vitest";
import { buildWhatsAppUrl } from "@/lib/support";

describe("support WhatsApp link", () => {
  it("builds a wa.me link with a prefilled message", () => {
    expect(buildWhatsAppUrl("Halo tim", "6281234567890")).toBe(
      "https://wa.me/6281234567890?text=Halo%20tim",
    );
  });

  it("omits the query string when the message is empty", () => {
    expect(buildWhatsAppUrl("   ", "6281234567890")).toBe("https://wa.me/6281234567890");
  });

  it("rejects malformed numbers instead of producing a dead link", () => {
    expect(buildWhatsAppUrl("hi", "0812")).toBeNull();
    expect(buildWhatsAppUrl("hi", "12345")).toBeNull();
    expect(buildWhatsAppUrl("hi", "6281234567890")).not.toBeNull();
  });
});
