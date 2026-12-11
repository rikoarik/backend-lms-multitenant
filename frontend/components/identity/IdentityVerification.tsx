import { useRef, useState } from "react";
import { Button, ButtonLink } from "@/components/ui/controls";
import { Field, Input } from "@/components/ui/forms";
import { Alert } from "@/components/ui/states";
import { useApp } from "@/lib/api/context";
import { useT } from "@/lib/i18n/provider";
import { useIdentityError } from "@/lib/forms/identity-error";
import { useAuthValidation } from "@/lib/forms/use-auth-validation";
import styles from "./identity.module.css";

export function IdentityVerification({
  initialEmail,
  organizationName,
  onBack,
  onContinue,
  signInHref,
  inSetup = false,
}: {
  initialEmail: string;
  organizationName?: string;
  onBack?: () => void;
  onContinue?: () => Promise<void>;
  signInHref?: string;
  inSetup?: boolean;
}) {
  const t = useT();
  const formatError = useIdentityError();
  const { ports } = useApp();
  const requestForm = useRef<HTMLFormElement>(null);
  const codeInput = useRef<HTMLInputElement>(null);
  const verifiedHeading = useRef<HTMLHeadingElement>(null);
  const requestValidation = useAuthValidation();
  const confirmValidation = useAuthValidation();
  const [email, setEmail] = useState(initialEmail);
  const [token, setToken] = useState("");
  const [acknowledged, setAcknowledged] = useState(false);
  const [enteringCode, setEnteringCode] = useState(false);
  const [verified, setVerified] = useState(false);
  const [pending, setPending] = useState<"request" | "confirm" | null>(null);
  const [requestError, setRequestError] = useState<string | null>(null);
  const [confirmError, setConfirmError] = useState<string | null>(null);
  const invalidCodeMessage = "This verification code is invalid, expired or already used.";
  const invalidCode = confirmError === invalidCodeMessage;

  const request = async () => {
    if (pending) return;
    setPending("request");
    setRequestError(null);
    try {
      await ports.actions.requestEmailVerification({ email });
      setAcknowledged(true);
      setEnteringCode(true);
      requestAnimationFrame(() => codeInput.current?.focus());
    } catch (error) {
      setRequestError(formatError(error, t("The verification request could not be completed.")));
    } finally {
      setPending(null);
    }
  };

  const confirm = async () => {
    if (pending || !token.trim()) return;
    setPending("confirm");
    setConfirmError(null);
    try {
      const result = await ports.actions.confirmEmailVerification({ token: token.trim() });
      if (result === "invalid_token") {
        setConfirmError(invalidCodeMessage);
        requestAnimationFrame(() => codeInput.current?.focus());
      } else {
        setToken("");
        setVerified(true);
        requestAnimationFrame(() => verifiedHeading.current?.focus());
      }
    } catch (error) {
      setConfirmError(formatError(error, t("The email address could not be verified.")));
    } finally {
      setPending(null);
    }
  };

  async function continueAfterVerification() {
    if (!onContinue || pending) return;
    setPending("confirm");
    setConfirmError(null);
    try {
      await onContinue();
    } catch {
      setConfirmError(t("Your email was verified, but your session could not be refreshed. Try again."));
    } finally {
      setPending(null);
    }
  }

  if (verified) {
    return (
      <div className={styles.stateFlow}>
        {inSetup ? (
          <h3 ref={verifiedHeading} tabIndex={-1}>{t("Email verified")}</h3>
        ) : (
          <h1 className={styles.title} ref={verifiedHeading} tabIndex={-1}>
            {t("Email verified")}
          </h1>
        )}
        {confirmError ? <Alert tone="danger">{confirmError}</Alert> : null}
        {onContinue ? (
          <Button variant="primary" loading={pending !== null} onClick={() => void continueAfterVerification()}>
            {t("Continue")}
          </Button>
        ) : (
          <>
            <p className={styles.sub}>
              {t(signInHref
                ? "Sign in to finish setting up your workspace."
                : "Sign in to continue to your workspaces.")}
            </p>
            {signInHref ? <ButtonLink href={signInHref} variant="primary">Sign in to continue setup</ButtonLink> : null}
            {onBack ? <Button variant="secondary" fullWidth onClick={onBack}>{t("Back to sign in")}</Button> : null}
          </>
        )}
      </div>
    );
  }

  return (
    <div className={styles.stack}>
      <div className={styles.headingBlock}>
        {inSetup ? <h3>{t("Verify your email")}</h3> : <h1 className={styles.title}>{t("Verify your email")}</h1>}
        {!enteringCode ? (
          <p className={styles.sub}>{t("Request a code or enter the one you already received.")}</p>
        ) : null}
      </div>
      {inSetup ? (
        <dl className={styles.context}>
          {organizationName ? (
            <>
              <dt>{t("Organization name")}</dt>
              <dd>{organizationName}</dd>
            </>
          ) : null}
          <dt>{t("Account email")}</dt>
          <dd dir="ltr">{email}</dd>
        </dl>
      ) : null}
      {!inSetup || !enteringCode ? (
        <form
          ref={requestForm}
          className={styles.stack}
          noValidate
          onChange={requestValidation.onChange}
          onSubmit={(event) => {
            event.preventDefault();
            if (requestValidation.validate(event.currentTarget)) void request();
          }}
        >
          {!inSetup ? (
            <Field
              label="Account email"
              htmlFor="verification-email"
              required
              error={requestValidation.errors["verification-email"]}
            >
              <Input
                id="verification-email"
                type="email"
                autoComplete="email"
                required
                disabled={pending !== null}
                value={email}
                onChange={(event) => {
                  setEmail(event.target.value);
                  setAcknowledged(false);
                  setRequestError(null);
                  setEnteringCode(false);
                }}
                className={styles.authInput}
              />
            </Field>
          ) : null}
          {!enteringCode ? (
            <>
              {requestError ? <Alert tone="danger">{requestError}</Alert> : null}
              <div className={inSetup ? styles.verificationActions : undefined}>
                {inSetup ? (
                  <Button
                    variant="tertiary"
                    className={styles.textAction}
                    disabled={pending !== null}
                    onClick={() => {
                      setEnteringCode(true);
                      requestAnimationFrame(() => codeInput.current?.focus());
                    }}
                  >
                    I already have a code
                  </Button>
                ) : null}
                <Button
                  type="submit"
                  variant="primary"
                  fullWidth={!inSetup}
                  loading={pending === "request"}
                  disabled={pending !== null}
                >
                  Request a verification code
                </Button>
              </div>
            </>
          ) : null}
        </form>
      ) : null}
      {enteringCode ? (
        <form
          className={styles.stack}
          noValidate
          onChange={confirmValidation.onChange}
          onSubmit={(event) => {
            event.preventDefault();
            if (confirmValidation.validate(event.currentTarget, {
              "verification-token": token.trim() ? undefined : "This field is required.",
            })) void confirm();
          }}
        >
          <div role="status" className={styles.requestNote}>
            {acknowledged ? t("Request received. Check your inbox and spam folder.") : null}
          </div>
          <Field
            label="Email verification code"
            htmlFor="verification-token"
            required
            error={confirmValidation.errors["verification-token"] ?? (invalidCode ? confirmError : undefined)}
          >
            <Input
              ref={codeInput}
              id="verification-token"
              placeholder="Paste the code from your email"
              autoComplete="one-time-code"
              autoCapitalize="none"
              spellCheck={false}
              required
              disabled={pending !== null}
              value={token}
              onChange={(event) => {
                setToken(event.target.value);
                setConfirmError(null);
              }}
              className={styles.authInput}
            />
          </Field>
          {confirmError && !invalidCode ? <Alert tone="danger">{confirmError}</Alert> : null}
          <Button
            type="submit"
            variant="primary"
            fullWidth={!inSetup}
            loading={pending === "confirm"}
            disabled={pending !== null}
            className={inSetup ? styles.alignEnd : styles.submitBtn}
          >
            {t("Confirm email address")}
          </Button>
        </form>
      ) : null}
      {enteringCode ? (
        <div className={styles.resendArea}>
          <div className={styles.resendRow}>
            <span>{t("Didn't receive a code?")}</span>
            <Button
              variant="tertiary"
              className={styles.textAction}
              loading={pending === "request"}
              disabled={pending !== null}
              onClick={() => {
                if (inSetup || (requestForm.current && requestValidation.validate(requestForm.current))) {
                  void request();
                }
              }}
            >
              {acknowledged ? "Resend code" : "Request a verification code"}
            </Button>
          </div>
          {requestError ? <Alert tone="danger">{requestError}</Alert> : null}
        </div>
      ) : !inSetup ? (
        <Button variant="tertiary" className={styles.textAction} disabled={pending !== null} onClick={() => {
          setEnteringCode(true);
          requestAnimationFrame(() => codeInput.current?.focus());
        }}>I already have a code</Button>
      ) : null}
      {onBack ? (
        <div className={styles.footerLinks}>
          <button type="button" className={styles.linkButton} disabled={pending !== null} onClick={onBack}>
            {t("Back to sign in")}
          </button>
        </div>
      ) : null}
    </div>
  );
}
