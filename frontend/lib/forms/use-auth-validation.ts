import { useState } from "react";
import type { FormEvent } from "react";

type FieldErrors = Partial<Record<string, string>>;

export function useAuthValidation() {
  const [errors, setErrors] = useState<FieldErrors>({});

  function validate(form: HTMLFormElement, extra: FieldErrors = {}, only?: string) {
    const next: FieldErrors = {};
    let firstInvalid: HTMLInputElement | undefined;

    for (const input of Array.from(form.elements)) {
      if (!(input instanceof HTMLInputElement) || !input.id || !input.willValidate || (only && input.id !== only)) continue;
      const error = input.validity.valueMissing
        ? "This field is required."
        : input.validity.typeMismatch && input.type === "email"
          ? "Enter a valid email address."
          : extra[input.id];
      if (error) {
        next[input.id] = error;
        firstInvalid ??= input;
      }
    }

    setErrors((previous) => only ? { ...previous, [only]: next[only] } : next);
    if (!firstInvalid) return true;
    const target = firstInvalid;
    requestAnimationFrame(() => target.focus());
    return false;
  }

  function clearField(id: string) {
    setErrors((previous) => {
      if (!previous[id]) return previous;
      return { ...previous, [id]: undefined };
    });
  }

  function onChange(event: FormEvent<HTMLFormElement>) {
    if (event.target instanceof HTMLInputElement) clearField(event.target.id);
  }

  return { errors, validate, onChange, clearField, clear: () => setErrors({}) };
}
