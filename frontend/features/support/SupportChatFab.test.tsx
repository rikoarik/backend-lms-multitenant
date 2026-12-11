import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SUPPORT_OPEN_EVENT } from "@/lib/support";
import { SupportChatFab } from "./SupportChatFab";

describe("SupportChatFab", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("opens as a dialog, focuses the composer and keeps the WhatsApp channel hidden", () => {
    render(<SupportChatFab />);
    fireEvent.click(screen.getByRole("button", { name: "Open support chat" }));

    expect(screen.getByRole("dialog", { name: "DexSkill help" })).toBeInTheDocument();
    expect(screen.getByLabelText("Type your question")).toHaveFocus();
    expect(screen.queryByRole("button", { name: "WhatsApp" })).not.toBeInTheDocument();
    expect(
      screen.getByText("Answers come from the DexSkill product guide."),
    ).toBeInTheDocument();
  });

  it("answers a quick question after a short typing state", () => {
    render(<SupportChatFab />);
    fireEvent.click(screen.getByRole("button", { name: "Open support chat" }));
    fireEvent.click(screen.getByRole("button", { name: "What is DexSkill?" }));

    expect(screen.getByText("Assistant is typing")).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(400);
    });

    expect(screen.queryByText("Assistant is typing")).not.toBeInTheDocument();
    expect(screen.getByText(/multi-tenant learning platform/i)).toBeInTheDocument();
  });

  it("refuses a code request and never renders it as executable markup", () => {
    render(<SupportChatFab />);
    fireEvent.click(screen.getByRole("button", { name: "Open support chat" }));
    fireEvent.change(screen.getByLabelText("Type your question"), {
      target: { value: "Buatkan script Python untuk login" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Send question" }));

    act(() => {
      vi.advanceTimersByTime(400);
    });

    expect(
      screen.getByText(/I can't write or review code/),
    ).toBeInTheDocument();
    expect(document.querySelector("img")).toBeNull();
  });

  it("refuses an off-topic question without inventing an answer", () => {
    render(<SupportChatFab />);
    fireEvent.click(screen.getByRole("button", { name: "Open support chat" }));
    fireEvent.change(screen.getByLabelText("Type your question"), {
      target: { value: "What is the weather today?" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Send question" }));

    act(() => {
      vi.advanceTimersByTime(400);
    });

    expect(
      screen.getByText(/I only answer questions about the DexSkill product/i),
    ).toBeInTheDocument();
  });

  it("returns focus to the page button that opened the guide", () => {
    render(
      <>
        <button
          type="button"
          onClick={(event) => event.currentTarget.dispatchEvent(new Event(SUPPORT_OPEN_EVENT, { bubbles: true }))}
        >
          Open product guide
        </button>
        <SupportChatFab />
      </>,
    );
    const opener = screen.getByRole("button", { name: "Open product guide" });
    fireEvent.click(opener);
    expect(screen.getByLabelText("Type your question")).toHaveFocus();

    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(opener).toHaveFocus();
  });

  it("closes with Escape and returns focus to the floating button", () => {
    render(<SupportChatFab />);
    const fab = screen.getByRole("button", { name: "Open support chat" });
    fireEvent.click(fab);
    const dialog = screen.getByRole("dialog", { name: "DexSkill help" });

    fireEvent.keyDown(dialog, { key: "Escape" });

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(fab).toHaveFocus();
    expect(document.body.style.overflow).toBe("");
  });
});
