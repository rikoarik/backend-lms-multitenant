import { Eye, EyeSlash } from "@phosphor-icons/react/dist/ssr";
import { useRef, useState, type ChangeEventHandler, type ReactNode } from "react";
import { Button } from "@/components/ui/controls";
import { Field, Input } from "@/components/ui/forms";
import { Alert } from "@/components/ui/states";
import { usePorts } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import { useIdentityError } from "@/lib/forms/identity-error";
import { useAuthValidation } from "@/lib/forms/use-auth-validation";
import styles from "./onboarding.module.css";

const passwordHint = "Use at least 10 characters, including a letter and a number or symbol.";
const confirmationHint = "Enter the same password again.";
const mismatchMessage = "Passwords do not match.";
const emailPattern = /^[^@\s]+@[^@\s.]+(?:\.[^@\s.]+)+$/;

function registrationPasswordError(password: string) {
  if (Array.from(password).length < 10) return "Use at least 10 characters.";
  if (!/\p{L}/u.test(password)) return "Add a letter.";
  if (!/\P{L}/u.test(password)) return "Add a number or symbol.";
  if (new TextEncoder().encode(password).length > 72) return "Choose a shorter password.";
}

export function RegistrationForm({ children, organizationError, onRegistered }: {
  children: (error: string | undefined, pending: boolean) => ReactNode;
  organizationError?: string;
  onRegistered: (email: string) => void;
}) {
  const t = useT();
  const formatError = useIdentityError();
  const { actions } = usePorts();
  const validation = useAuthValidation();
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const emailInput = useRef<HTMLInputElement>(null);
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [passwordTouched, setPasswordTouched] = useState(false);
  const [confirmationTouched, setConfirmationTouched] = useState(false);
  const [pending, setPending] = useState(false);
  const [conflict, setConflict] = useState(false);
  const [error, setError] = useState<string>();

  async function register() {
    if (pending) return;
    setPending(true);
    setConflict(false);
    setError(undefined);
    try {
      const result = await actions.registerAccount({ displayName: displayName.trim(), email: email.trim(), password });
      if (result === "created") onRegistered(email.trim());
      if (result === "conflict") {
        setConflict(true);
        requestAnimationFrame(() => emailInput.current?.focus());
      }
      if (result === "invalid") setError("Check your name, email and password, then try again.");
    } catch (failure) {
      setError(formatError(failure, "The account could not be created. Try again."));
    } finally {
      setPending(false);
    }
  }

  const nameLength = Array.from(displayName.trim()).length;
  const passwordError = registrationPasswordError(password);
  const passwordsMatch = Boolean(password && confirmation && password === confirmation);
  const showMismatch = Boolean(confirmation && !passwordsMatch && (confirmationTouched || !password.startsWith(confirmation)));
  const passwordFeedback = !password ? { message: passwordHint }
    : !passwordError ? { message: "Password meets the requirements.", tone: "success" as const }
    : { message: passwordError, tone: passwordTouched ? "danger" as const : undefined };
  const confirmationFeedback = passwordsMatch ? { message: "Passwords match.", tone: "success" as const }
    : showMismatch ? { message: mismatchMessage, tone: "danger" as const }
    : { message: confirmationHint };

  return (
    <form className={styles.stack} noValidate onChange={validation.onChange} onSubmit={(event) => {
      event.preventDefault();
      if (validation.validate(event.currentTarget, {
        "org-name": organizationError,
        "register-name": nameLength < 2 || nameLength > 100 ? "Enter a name between 2 and 100 characters." : undefined,
        "register-email": !emailPattern.test(email.trim()) || new TextEncoder().encode(email.trim()).length > 320 ? "Enter a valid email address." : undefined,
        "register-password": passwordError,
        "register-confirm": confirmation !== password ? mismatchMessage : undefined,
      })) void register();
    }}>
      <div className={`${styles.formGrid} ${styles.registrationGrid}`}>
        <div className={styles.gridFull}>{children(validation.errors["org-name"], pending)}</div>
        <Field label="Full name" htmlFor="register-name" required error={validation.errors["register-name"]}>
          <Input id="register-name" autoComplete="name" value={displayName} disabled={pending} onChange={(event) => setDisplayName(event.target.value)} />
        </Field>
        <Field label="Owner email" htmlFor="register-email" required error={validation.errors["register-email"] ?? (conflict ? "We could not create an account with this email. Sign in if you already have an account." : undefined)}>
          <Input ref={emailInput} id="register-email" type="email" autoComplete="email" value={email} disabled={pending} onChange={(event) => { setEmail(event.target.value); setConflict(false); }} />
        </Field>
        <Field label="Password" htmlFor="register-password" required liveFeedback={passwordFeedback} error={validation.errors["register-password"]}>
          <PasswordInput id="register-password" value={password} disabled={pending}
            showLabel="Show password" hideLabel="Hide password" onLeave={() => setPasswordTouched(true)}
            onChange={(event) => { setPassword(event.target.value); validation.clearField("register-confirm"); }} />
        </Field>
        <Field label="Confirm password" htmlFor="register-confirm" required liveFeedback={confirmationFeedback} error={validation.errors["register-confirm"]}>
          <PasswordInput id="register-confirm" value={confirmation} disabled={pending}
            showLabel="Show password confirmation" hideLabel="Hide password confirmation" onLeave={() => setConfirmationTouched(true)}
            onChange={(event) => setConfirmation(event.target.value)} />
        </Field>
      </div>
      {error ? <Alert tone="danger">{t(error)}</Alert> : null}
      <div className={styles.actions}>
        <Button type="submit" variant="primary" loading={pending}>{t("Create owner account")}</Button>
      </div>
    </form>
  );
}

function PasswordInput({ id, value, disabled, showLabel, hideLabel, onChange, onLeave }: {
  id: string;
  value: string;
  disabled: boolean;
  showLabel: string;
  hideLabel: string;
  onChange: ChangeEventHandler<HTMLInputElement>;
  onLeave: () => void;
}) {
  const t = useT();
  const [visible, setVisible] = useState(false);
  const VisibilityIcon = visible ? EyeSlash : Eye;

  return (
    <div className={styles.passwordRow} onBlur={(event) => {
      if (!event.currentTarget.contains(event.relatedTarget)) onLeave();
    }}>
      <Input id={id} type={visible ? "text" : "password"} autoComplete="new-password"
        autoCapitalize="none" spellCheck={false} value={value} disabled={disabled} onChange={onChange} />
      <button type="button" className={styles.passwordToggle} disabled={disabled} aria-controls={id}
        aria-label={t(visible ? hideLabel : showLabel)} onClick={() => setVisible((previous) => !previous)}>
        <VisibilityIcon weight="bold" aria-hidden="true" />
      </button>
    </div>
  );
}
