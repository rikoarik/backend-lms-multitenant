import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach, vi } from "vitest";

afterEach(() => cleanup());

// Deterministic test clock helpers: no hidden real timers in unit tests.
vi.stubGlobal("matchMedia", (query: string) => ({
  matches: false,
  media: query,
  onchange: null,
  addListener: () => undefined,
  removeListener: () => undefined,
  addEventListener: () => undefined,
  removeEventListener: () => undefined,
  dispatchEvent: () => false,
}));

class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
vi.stubGlobal("ResizeObserver", ResizeObserverStub);

// jsdom ships a stub <dialog> showModal/close that throws "Not implemented".
// Override unconditionally with a minimal controllable polyfill so
// ConfirmDialog open/close effects work in unit tests.
if (typeof HTMLDialogElement !== "undefined") {
  const proto = HTMLDialogElement.prototype as HTMLDialogElement & { showModal?: () => void; close?: () => void };
  Object.defineProperty(proto, "showModal", {
    value(this: HTMLDialogElement) {
      Object.defineProperty(this, "open", { value: true, configurable: true });
      this.setAttribute("open", "");
    },
    configurable: true,
    writable: true,
  });
  Object.defineProperty(proto, "close", {
    value(this: HTMLDialogElement) {
      Object.defineProperty(this, "open", { value: false, configurable: true });
      this.removeAttribute("open");
    },
    configurable: true,
    writable: true,
  });
}
