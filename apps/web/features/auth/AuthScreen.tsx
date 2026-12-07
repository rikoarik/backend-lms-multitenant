"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import {
  ArrowRight,
  Check,
  EnvelopeSimple,
  Eye,
  EyeSlash,
  Lock,
  ShieldCheck,
  WarningCircle,
} from "@phosphor-icons/react/dist/ssr";
import { motion, useReducedMotion } from "motion/react";
import { useApp, useScreenData } from "@/lib/api/context";
import { actionErrorMessage } from "@/lib/api/action-error";
import type { AuthPayload, VerifyMfaResult } from "@/lib/api/types";
import { useT } from "@/lib/i18n/provider";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { Button, Badge } from "@/components/ui/controls";
import { Field, Input } from "@/components/ui/forms";
import { LanguageSwitcher } from "@/components/ui/LanguageSwitcher";
import { FlutedBackdrop } from "@/components/ui/FlutedBackdrop";
import styles from "./auth.module.css";

type View = "sign-in" | "mfa" | "reset-request" | "reset-sent" | "reset-confirm" | "reset-done" | "expired";

interface PreviewPreset {
  url: string;
  badge: string;
  heading: string;
  roleLabel: string;
  nav: readonly string[];
  metrics: readonly { label: string; value: string; delta: string }[];
  bars: readonly number[];
}

const PREVIEW_PRESETS = {
  owner: {
    url: "nusantara.dexskill.demo/overview",
    badge: "Growth · active",
    heading: "Nusantara Institute overview",
    roleLabel: "Tenant owner",
    nav: ["Overview", "Branches", "Members", "Offerings", "Evaluation", "Gradebook"],
    metrics: [
      { label: "Active learners", value: "1,840", delta: "+12%" },
      { label: "Completion rate", value: "72%", delta: "+3.1 pts" },
      { label: "Active offerings", value: "46", delta: "+2 wk" },
    ],
    bars: [58, 74, 38, 28, 92, 82, 68],
  },
  learner: {
    url: "nusantara.dexskill.demo/learn",
    badge: "Learner mode",
    heading: "My learning workspace",
    roleLabel: "Learner · 2 campuses",
    nav: ["Home", "My courses", "Assessments", "Live sessions", "Certificates", "Messages"],
    metrics: [
      { label: "Lessons this week", value: "12", delta: "On track" },
      { label: "Course progress", value: "68%", delta: "3 active" },
      { label: "Upcoming tasks", value: "3", delta: "Next 48h" },
    ],
    bars: [44, 24, 72, 34, 48, 96, 62],
  },
  platform: {
    url: "platform.dexskill.demo/overview",
    badge: "Control plane",
    heading: "Platform tenant directory",
    roleLabel: "Platform superadmin",
    nav: ["Overview", "Tenants", "Plans", "Audit log", "Support cases", "Security"],
    metrics: [
      { label: "Active tenants", value: "28", delta: "6 sectors" },
      { label: "Provisioned seats", value: "14.2k", delta: "99.9%" },
      { label: "Open cases", value: "4", delta: "Bounded" },
    ],
    bars: [64, 68, 72, 70, 88, 84, 79],
  },
} satisfies Record<string, PreviewPreset>;

function initialsFor(label: string): string {
  const parts = label.trim().split(/\s+/).filter(Boolean);
  const [first = "", second = ""] = parts;
  if (!first) return "DS";
  if (!second) return first.slice(0, 2).toUpperCase();
  return `${first.charAt(0)}${second.charAt(0)}`.toUpperCase();
}

function shortRole(persona: string): string {
  const lower = persona.toLowerCase();
  if (lower.includes("platform")) return "Platform";
  if (lower.includes("learner")) return "Learner";
  return "Owner";
}

function presetForEmail(email: string): PreviewPreset {
  const lower = email.toLowerCase();
  if (lower.includes("student") || lower.includes("learner")) return PREVIEW_PRESETS.learner!;
  if (lower.includes("platform")) return PREVIEW_PRESETS.platform!;
  return PREVIEW_PRESETS.owner!;
}

export function AuthScreen() {
  const { isDemo } = useApp();
  return isDemo ? <DemoAuthScreen /> : <AuthContent />;
}

function DemoAuthScreen() {
  const { data, status, error, reload } = useScreenData("AU-01");
  if (status === "loading") return <LoadingState label="Loading sign-in" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <AuthContent data={data} />;
}

function AuthContent({ data }: { data?: AuthPayload }) {
  const t = useT();
  const { ports, refreshSession } = useApp();
  const router = useRouter();
  const reducedMotion = useReducedMotion();

  const [view, setView] = useState<View>(
    data?.variant === "expired" ? "expired" : data?.variant === "reset-confirm" ? "reset-confirm" : "sign-in",
  );
  const firstDemoAccount = data?.demoAccounts[0];
  const [email, setEmail] = useState(firstDemoAccount?.email ?? "");
  const [password, setPassword] = useState(firstDemoAccount?.password ?? "");
  const [showPassword, setShowPassword] = useState(false);
  const [challengeId, setChallengeId] = useState<string | null>(null);
  const [mfaHint, setMfaHint] = useState(data?.mfaHint ?? "");
  const [code, setCode] = useState("");
  const [resetEmail, setResetEmail] = useState("");
  const [resetToken, setResetToken] = useState(data?.demoResetToken ?? "");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [resetError, setResetError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<{ tone: "danger" | "warning" | "success" | "info"; text: string } | null>(null);
  const activePreview = data ? presetForEmail(email) : null;

  const submitSignIn = async () => {
    setBusy(true);
    setMessage(null);
    try {
      const result = await ports.actions.startSignIn({ email, password });
      if (result.status === "invalid" || result.status === "locked") {
        setMessage({ tone: "danger", text: result.message });
        return;
      }
      if (result.status === "ok") {
        if (!data) await refreshSession();
        router.replace(result.redirectTo);
        return;
      }
      if (!data) {
        setMessage({ tone: "danger", text: t("Multi-factor sign-in is currently unavailable.") });
        return;
      }
      setChallengeId(result.challengeId);
      setMfaHint(result.hint);
      setView("mfa");
      setMessage({ tone: "info", text: "Password accepted in the demo. A second factor is required." });
    } catch (error) {
      setMessage({
        tone: "danger",
        text: actionErrorMessage(error, "Sign-in could not be completed. Your input has been preserved."),
      });
    } finally {
      setBusy(false);
    }
  };

  const submitMfa = async () => {
    if (!challengeId) return;
    setBusy(true);
    setMessage(null);
    try {
      const result: VerifyMfaResult = await ports.actions.verifyMfa({ challengeId, code });
      if (result.status === "ok") {
        setMessage({ tone: "success", text: "Demo verification succeeded. Redirecting to your workspace." });
        router.push(result.redirectTo);
        return;
      }
      if (result.status === "expired") {
        setView("sign-in");
        setChallengeId(null);
        setMessage({ tone: "danger", text: result.message });
        return;
      }
      setMessage({
        tone: "danger",
        text: t("{message} {attempts} attempt(s) left.", {
          message: t(result.message),
          attempts: result.attemptsLeft,
        }),
      });
    } catch (error) {
      setMessage({ tone: "danger", text: actionErrorMessage(error, "Verification could not be completed.") });
    } finally {
      setBusy(false);
    }
  };

  const submitReset = async () => {
    setBusy(true);
    setMessage(null);
    try {
      const result = await ports.actions.requestPasswordReset({ email: resetEmail });
      setMessage({ tone: "success", text: result.message });
      setView("reset-sent");
    } catch (error) {
      setMessage({ tone: "danger", text: actionErrorMessage(error, "The reset request could not be completed.") });
    } finally {
      setBusy(false);
    }
  };

  const submitResetConfirm = async () => {
    setBusy(true);
    setResetError(null);
    try {
      const result = await ports.actions.completePasswordReset({
        token: resetToken,
        password: newPassword,
        confirm: confirmPassword,
      });
      if (result.status === "done") {
        setMessage({ tone: "success", text: result.message });
        setView("reset-done");
        return;
      }
      setResetError(result.message);
    } catch (error) {
      setResetError(actionErrorMessage(error, "The reset could not be completed. Your input has been preserved."));
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className={styles.splitShell} aria-label={t("Authentication")}>
      <div className={styles.splitGrid} data-mode={data ? "demo" : "live"}>
        {/* Left Side - Crisp White Framed Form Panel */}
        <div className={styles.formPane}>
          <div className={styles.paneTop}>
            <Link href="/" className={styles.brandLink} aria-label={t("DexSkill home")}>
              <span className={styles.brandMark}>DS</span>
              <span className={styles.brandText}>DexSkill</span>
            </Link>
            <div className={styles.paneTopActions}>
              <LanguageSwitcher />
              <Link href="/" className={styles.backLink}>
                {t("Back to home")}
              </Link>
            </div>
          </div>

          <div className={styles.formWrap}>
            <div key={view} className={styles.viewPanel}>
              {view === "sign-in" ? (
                <>
                  <div className={styles.headingBlock}>
                    {data ? (
                      <span className={styles.stepPill}>
                        <Lock size={13} weight="bold" aria-hidden="true" />
                        <span>{t("Simulated sign-in · Step 1 of 2")}</span>
                      </span>
                    ) : null}
                    <h1 className={styles.title}>{t("Sign in to your account")}</h1>
                    {data ? (
                      <p className={styles.sub}>
                        {t("One global account across organizations. This demo never stores or transmits credentials.")}
                      </p>
                    ) : null}
                  </div>

                  {data ? (
                    <>
                      <div className={styles.demoStrip} role="group" aria-label={t("Demo accounts")}>
                        {data.demoAccounts.map((account) => {
                          const selected = email.toLowerCase() === account.email.toLowerCase();
                          return (
                            <button
                              key={account.email}
                              type="button"
                              className={styles.demoChip}
                              data-active={selected ? "true" : "false"}
                              aria-pressed={selected}
                              title={`${account.label} (${account.persona}) · ${account.email}`}
                              onClick={() => {
                                setEmail(account.email);
                                setPassword(account.password);
                                setMessage(null);
                                setView("sign-in");
                              }}
                            >
                              <span className={styles.demoChipAvatar} aria-hidden="true">
                                {selected ? <Check size={12} weight="bold" /> : initialsFor(account.label)}
                              </span>
                              <span className={styles.demoChipText}>
                                <span className={styles.demoChipName}>{account.label.split(" ")[0]}</span>
                                <span className={styles.demoChipRole}>{t(shortRole(account.persona))}</span>
                              </span>
                            </button>
                          );
                        })}
                      </div>

                      <div className={styles.orDivider} aria-hidden="true">
                        <span className={styles.orLine} />
                        <span>{t("or continue with email")}</span>
                        <span className={styles.orLine} />
                      </div>
                    </>
                  ) : null}

                  <form
                    className={styles.stack}
                    onSubmit={(event) => {
                      event.preventDefault();
                      void submitSignIn();
                    }}
                  >
                    <Field label="Email" htmlFor="signin-email" required>
                      <Input
                        id="signin-email"
                        type="email"
                        autoComplete="username"
                        value={email}
                        onChange={(event) => setEmail(event.target.value)}
                        placeholder="you@example.org"
                        className={styles.authInput}
                      />
                    </Field>
                    <Field
                      label="Password"
                      htmlFor="signin-password"
                      required
                      hint={firstDemoAccount ? `${t("Demo password")}: ${firstDemoAccount.password}` : undefined}
                    >
                      <div className={styles.passwordRow}>
                        <Input
                          id="signin-password"
                          type={showPassword ? "text" : "password"}
                          autoComplete="current-password"
                          value={password}
                          onChange={(event) => setPassword(event.target.value)}
                          className={`${styles.authInput} ${styles.passwordInput}`}
                        />
                        <button
                          type="button"
                          aria-label={showPassword ? t("Hide password") : t("Show password")}
                          className={styles.passwordToggle}
                          onClick={() => setShowPassword((value) => !value)}
                        >
                          {showPassword ? <EyeSlash size={16} weight="bold" aria-hidden="true" /> : <Eye size={16} weight="bold" aria-hidden="true" />}
                        </button>
                      </div>
                    </Field>
                    {message ? <Alert tone={message.tone}>{message.text}</Alert> : null}
                    <Button
                      type="submit"
                      variant="primary"
                      fullWidth
                      loading={busy}
                      className={styles.submitBtn}
                    >
                      <span>{t("Continue")}</span>
                      <ArrowRight size={16} weight="bold" aria-hidden="true" className={styles.submitArrow} />
                    </Button>
                    {data ? (
                      <div className={styles.footerLinks}>
                        <button
                          type="button"
                          className={styles.linkButton}
                          onClick={() => {
                            setMessage(null);
                            setView("reset-request");
                          }}
                        >
                          {t("Forgot password")}
                        </button>
                        <Link href="/account/workspaces" className={styles.footerLink}>
                          {t("Use another workspace")}
                        </Link>
                      </div>
                    ) : null}
                  </form>
                </>
              ) : null}

              {view === "mfa" ? (
                <>
                  <div className={styles.headingBlock}>
                    <span className={styles.stepPillAccent}>
                      <ShieldCheck size={14} weight="bold" aria-hidden="true" />
                      <span>{t("Step 2 of 2 · Second factor")}</span>
                    </span>
                    <h1 className={styles.title}>{t("Verify it’s you")}</h1>
                    <p className={styles.sub}>
                      {t("Enter the six-digit code from your authenticator. In this demo the code is")} <strong>246810</strong>;
                      {t("no real factor is enrolled.")}
                    </p>
                  </div>

                  <form
                    className={styles.stack}
                    onSubmit={(event) => {
                      event.preventDefault();
                      void submitMfa();
                    }}
                  >
                    <Field label="Verification code" htmlFor="mfa-code" required hint={mfaHint}>
                      <Input
                        id="mfa-code"
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        maxLength={6}
                        value={code}
                        onChange={(event) => setCode(event.target.value.replace(/\D/g, ""))}
                        placeholder="000000"
                        className={styles.otpInput}
                      />
                    </Field>
                    <div className={styles.otpHelperRow}>
                      <span className={styles.otpHelperLabel}>{email}</span>
                      <button
                        type="button"
                        className={styles.quickFillButton}
                        onClick={() => setCode("246810")}
                      >
                        {t("Fill demo code 246810")}
                      </button>
                    </div>
                    {message ? <Alert tone={message.tone}>{message.text}</Alert> : null}
                    <Button
                      type="submit"
                      variant="primary"
                      fullWidth
                      loading={busy}
                      className={styles.submitBtn}
                    >
                      <span>{t("Verify and continue")}</span>
                      <ArrowRight size={16} weight="bold" aria-hidden="true" className={styles.submitArrow} />
                    </Button>
                    <div className={styles.footerLinks}>
                      <button
                        type="button"
                        className={styles.linkButton}
                        onClick={() => {
                          setView("sign-in");
                          setChallengeId(null);
                          setCode("");
                          setMessage(null);
                        }}
                      >
                        {t("Use a different account")}
                      </button>
                    </div>
                  </form>
                </>
              ) : null}

              {view === "reset-request" ? (
                <>
                  <div className={styles.headingBlock}>
                    <span className={styles.stepPill}>
                      <EnvelopeSimple size={13} weight="bold" aria-hidden="true" />
                      <span>{t("Account recovery")}</span>
                    </span>
                    <h1 className={styles.title}>{t("Reset your password")}</h1>
                    <p className={styles.sub}>
                      {t("For privacy, the response is the same whether or not an account exists. No email is sent in this demo.")}
                    </p>
                  </div>

                  <form
                    className={styles.stack}
                    onSubmit={(event) => {
                      event.preventDefault();
                      void submitReset();
                    }}
                  >
                    <Field label="Account email" htmlFor="reset-email" required>
                      <Input
                        id="reset-email"
                        type="email"
                        value={resetEmail}
                        onChange={(event) => setResetEmail(event.target.value)}
                        placeholder="you@example.org"
                        className={styles.authInput}
                      />
                    </Field>
                    {message ? <Alert tone={message.tone}>{message.text}</Alert> : null}
                    <Button type="submit" variant="primary" fullWidth loading={busy} className={styles.submitBtn}>
                      <span>{t("Request a reset link")}</span>
                      <ArrowRight size={16} weight="bold" aria-hidden="true" className={styles.submitArrow} />
                    </Button>
                    <div className={styles.footerLinks}>
                      <button
                        type="button"
                        className={styles.linkButton}
                        onClick={() => {
                          setMessage(null);
                          setView("sign-in");
                        }}
                      >
                        {t("Back to sign in")}
                      </button>
                    </div>
                  </form>
                </>
              ) : null}

              {view === "reset-sent" ? (
                <div className={styles.stateFlow}>
                  <div className={styles.stateMedallionSuccess} aria-hidden="true">
                    <EnvelopeSimple size={20} weight="bold" />
                  </div>
                  <Badge tone="success" icon="check">
                    Request recorded
                  </Badge>
                  <h1 className={styles.title}>{t("Check your email")}</h1>
                  <p className={styles.sub}>{message?.text}</p>
                  <Alert tone="info" title="Not a real delivery">
                    This frontend cannot send email or reset a credential. The next screen is explicitly a demo reset
                    surface, not proof of delivery.
                  </Alert>
                  <div className={styles.stateActions}>
                    <Button
                      variant="primary"
                      fullWidth
                      className={styles.submitBtn}
                      onClick={() => setView("reset-confirm")}
                    >
                      <span>{t("Open the reset screen (demo)")}</span>
                      <ArrowRight size={16} weight="bold" aria-hidden="true" className={styles.submitArrow} />
                    </Button>
                    <Button
                      variant="tertiary"
                      fullWidth
                      onClick={() => {
                        setMessage(null);
                        setView("sign-in");
                      }}
                    >
                      Return to sign in
                    </Button>
                  </div>
                </div>
              ) : null}

              {view === "reset-confirm" && data ? (
                <>
                  <div className={styles.headingBlock}>
                    <span className={styles.stepPill}>
                      <Lock size={13} weight="bold" aria-hidden="true" />
                      <span>{t("Simulated reset")}</span>
                    </span>
                    <h1 className={styles.title}>{t("Choose a new password")}</h1>
                    <p className={styles.sub}>
                      {t("The demo token is")} <strong>{data.demoResetToken}</strong>;{" "}
                      {t("try a wrong token, a short password or mismatched confirmation to see each error.")}
                    </p>
                  </div>

                  <form
                    className={styles.stack}
                    onSubmit={(event) => {
                      event.preventDefault();
                      void submitResetConfirm();
                    }}
                  >
                    <Field label="Reset token" htmlFor="reset-token" required hint={t("Demo token: {token}", { token: data.demoResetToken })}>
                      <Input
                        id="reset-token"
                        value={resetToken}
                        onChange={(event) => setResetToken(event.target.value)}
                        className={styles.authInput}
                      />
                    </Field>
                    <Field label="New password" htmlFor="reset-password" required hint="At least 10 characters. Not stored.">
                      <Input
                        id="reset-password"
                        type="password"
                        autoComplete="new-password"
                        value={newPassword}
                        onChange={(event) => setNewPassword(event.target.value)}
                        className={styles.authInput}
                      />
                    </Field>
                    <Field label="Confirm new password" htmlFor="reset-confirm" required>
                      <Input
                        id="reset-confirm"
                        type="password"
                        autoComplete="new-password"
                        value={confirmPassword}
                        onChange={(event) => setConfirmPassword(event.target.value)}
                        className={styles.authInput}
                      />
                    </Field>
                    {resetError ? (
                      <Alert tone="danger" title="Password not changed">
                        {resetError}
                      </Alert>
                    ) : null}
                    <Button type="submit" variant="primary" fullWidth loading={busy} className={styles.submitBtn}>
                      <span>{t("Change password (demo)")}</span>
                      <ArrowRight size={16} weight="bold" aria-hidden="true" className={styles.submitArrow} />
                    </Button>
                    <div className={styles.footerLinks}>
                      <button
                        type="button"
                        className={styles.linkButton}
                        onClick={() => {
                          setResetError(null);
                          setView("sign-in");
                        }}
                      >
                        {t("Back to sign in")}
                      </button>
                    </div>
                  </form>
                </>
              ) : null}

              {view === "reset-done" ? (
                <div className={styles.stateFlow}>
                  <div className={styles.stateMedallionSuccess} aria-hidden="true">
                    <Check size={20} weight="bold" />
                  </div>
                  <Badge tone="success" icon="check">
                    Demo complete
                  </Badge>
                  <h1 className={styles.title}>{t("Password changed (demo)")}</h1>
                  <p className={styles.sub}>{message?.text}</p>
                  <Alert tone="info" title="No credential stored">
                    No password, token or account was changed. A production reset requires server-side token validation,
                    single use, expiry and audit.
                  </Alert>
                  <div className={styles.stateActions}>
                    <Button
                      variant="secondary"
                      fullWidth
                      className={styles.submitBtn}
                      onClick={() => {
                        setMessage(null);
                        setView("sign-in");
                      }}
                    >
                      Return to sign in
                    </Button>
                  </div>
                </div>
              ) : null}

              {view === "expired" ? (
                <div className={styles.stateFlow}>
                  <div className={styles.stateMedallionDanger} aria-hidden="true">
                    <WarningCircle size={20} weight="bold" />
                  </div>
                  <Badge tone="danger" icon="alert">
                    Link expired
                  </Badge>
                  <h1 className={styles.title}>{t("This sign-in or reset link has expired")}</h1>
                  <p className={styles.sub}>
                    {t(
                      "Request a new link from the sign-in screen. Expired links cannot be reused; this demo does not expose any account details for an expired token.",
                    )}
                  </p>
                  <div className={styles.stateActions}>
                    <Button
                      variant="primary"
                      fullWidth
                      className={styles.submitBtn}
                      onClick={() => setView("reset-request")}
                    >
                      <span>{t("Request a new link")}</span>
                      <ArrowRight size={16} weight="bold" aria-hidden="true" className={styles.submitArrow} />
                    </Button>
                  </div>
                </div>
              ) : null}
            </div>
          </div>

          {data ? (
            <p className={styles.paneBottom}>
              {t("Synthetic identities only. Selecting a demo chip fills the form without signing in.")} ·{" "}
              <span className={styles.paneBottomMono}>{data.supportEmail}</span>
            </p>
          ) : null}
        </div>

        {activePreview ? <aside className={styles.visualPane} aria-label={t("DexSkill workspace preview")}>
          <div className={styles.flutedLayer} aria-hidden="true">
            <div className={styles.flutedFallback} />
            <FlutedBackdrop className={styles.flutedCanvas} />
          </div>

          <div className={styles.visualInner}>
            <div className={styles.quoteWrap}>
              <motion.div
                initial={false}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.2 }}
                className={styles.authorRow}
              >
                <span className={styles.authorAvatar} aria-hidden="true">
                  NI
                </span>
                <div>
                  <div className={styles.authorName}>Nusantara Institute</div>
                  <div className={styles.authorRole}>
                    {t(activePreview.roleLabel)} · {t(activePreview.badge)}
                  </div>
                </div>
              </motion.div>

              <motion.blockquote
                initial={false}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.2 }}
                className={styles.quote}
              >
                {t("“Every campus, cohort, and permission stays in one calm workspace from day one.”")}
              </motion.blockquote>
            </div>

            <div className={styles.mockupAnchor} aria-hidden="true">
              <motion.div
                key={activePreview.url}
                initial={reducedMotion ? false : { opacity: 0.92, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.22, ease: [0.22, 1, 0.36, 1] }}
                className={styles.mockupWindow}
              >
                <div className={styles.mockupChrome}>
                  <span className={styles.dotOne} />
                  <span className={styles.dotTwo} />
                  <span className={styles.dotThree} />
                  <span className={styles.chromeUrl}>{activePreview.url}</span>
                  <span className={styles.chromeTag}>{t(activePreview.badge)}</span>
                </div>

                <div className={styles.mockupBody}>
                  <div className={styles.mockupSidebar}>
                    <div className={styles.mockupBrand}>
                      <span className={styles.mockupLogo}>DS</span>
                      <span className={styles.mockupBrandName}>DexSkill</span>
                    </div>
                    <ul className={styles.mockupNav}>
                      {activePreview.nav.map((item, idx) => (
                        <li key={item} className={idx === 0 ? styles.mockupNavActive : styles.mockupNavItem}>
                          {t(item)}
                        </li>
                      ))}
                    </ul>
                  </div>

                  <div className={styles.mockupContent}>
                    <div className={styles.mockupHeader}>
                      <div>
                        <p className={styles.mockupKicker}>{t(activePreview.roleLabel)}</p>
                        <p className={styles.mockupTitle}>{t(activePreview.heading)}</p>
                      </div>
                      <span className={styles.mockupPill}>{t("Synthetic preview")}</span>
                    </div>

                    <div className={styles.mockupMetrics}>
                      {activePreview.metrics.map((metric) => (
                        <div key={metric.label} className={styles.mockupMetricCard}>
                          <span className={styles.mockupMetricLabel}>{t(metric.label)}</span>
                          <div className={styles.mockupMetricRow}>
                            <span className={styles.mockupMetricValue}>{metric.value}</span>
                            <span className={styles.mockupMetricDelta}>{t(metric.delta)}</span>
                          </div>
                        </div>
                      ))}
                    </div>

                    <div className={styles.mockupChartCard}>
                      <div className={styles.mockupChartTop}>
                        <span>{t("Weekly learning activity")}</span>
                        <span className={styles.mockupChartMeta}>{t("7-day window")}</span>
                      </div>
                      <div className={styles.mockupBars}>
                        {activePreview.bars.map((pct, index) => (
                          <div key={index} className={styles.mockupBarTrack}>
                            <div
                              className={pct >= 88 ? styles.mockupBarPeak : styles.mockupBarFill}
                              style={{ height: `${pct}%` }}
                            />
                          </div>
                        ))}
                      </div>
                    </div>
                  </div>
                </div>
              </motion.div>
            </div>
          </div>
        </aside> : null}
      </div>
    </section>
  );
}
