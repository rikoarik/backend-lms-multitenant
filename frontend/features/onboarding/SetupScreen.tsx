"use client";

import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { useApp, useScreenData } from "@/lib/api/context";
import { actionErrorMessage } from "@/lib/api/action-error";
import type { OnboardingSetupPayload, PresetKey, SlugCheckResult } from "@/lib/api/types";
import { Badge, Button, ButtonLink } from "@/components/ui/controls";
import { Card, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { Field, Input, Select } from "@/components/ui/forms";
import { useT } from "@/lib/i18n/provider";
import { setupSignInHref } from "@/lib/auth-entry";
import { IdentityVerification } from "@/components/identity/IdentityVerification";
import { useAuthValidation } from "@/lib/forms/use-auth-validation";
import { RegistrationForm } from "./RegistrationForm";
import styles from "./onboarding.module.css";

const draftKey = "lms.setup.organization";

function readOrganizationDraft() {
  try {
    return typeof window === "undefined" ? "" : window.sessionStorage.getItem(draftKey) ?? "";
  } catch {
    return "";
  }
}

function saveOrganizationDraft(value: string) {
  try {
    if (value) window.sessionStorage.setItem(draftKey, value);
    else window.sessionStorage.removeItem(draftKey);
  } catch {
    // In-memory editing still works when browser storage is disabled.
  }
}

function nameError(value: string) {
  if (!value.trim()) return "This field is required.";
  const length = new TextEncoder().encode(value.trim()).length;
  if (length < 2) return "Enter a longer name.";
  if (length > 200) return "Enter a shorter name.";
}

function slugError(value: string) {
  if (!value) return "This field is required.";
  if (value.length < 3 || value.length > 40 || !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(value)) {
    return "Use 3 to 40 lowercase letters or numbers, separated by single hyphens.";
  }
}

export function SetupScreen() {
  const { isDemo } = useApp();
  const { data, status, error, reload } = useScreenData("ON-02", {}, isDemo ? "session" : "public");
  if (status === "loading") return <LoadingState label="Loading setup" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <SetupWizard data={data} />;
}

function SetupWizard({ data }: { data: OnboardingSetupPayload }) {
  const t = useT();
  const { ports, session, sessionStatus, sessionError, refreshSession } = useApp();
  const demo = data.mode === "demo" ? data : null;
  const [requestedStep, setStep] = useState(0);
  const [organizationName, setOrganizationName] = useState(() => demo ? "" : readOrganizationDraft());
  const [registeredEmail, setRegisteredEmail] = useState<string>();
  const validation = useAuthValidation();
  const stepContent = useRef<HTMLDivElement>(null);
  const firstTemplate = useRef<HTMLButtonElement>(null);
  const templateErrorId = useId();
  const [templateError, setTemplateError] = useState(false);
  const branchForm = useRef<HTMLFormElement>(null);
  const [demoOwnerEmail, setDemoOwnerEmail] = useState("");
  const [ownership, setOwnership] = useState("owner");
  const [template, setTemplate] = useState<PresetKey | null>(demo?.defaultTemplate ?? null);
  const [slug, setSlug] = useState(demo?.slugSuggestion ?? "");
  const [branchName, setBranchName] = useState(demo?.branchSeed[0] ?? "");
  const [slugResult, setSlugResult] = useState<SlugCheckResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [errorText, setErrorText] = useState<string | null>(null);
  const [provisioned, setProvisioned] = useState<{
    status: "queued" | "created";
    reference: string;
    message: string;
  } | null>(null);

  const canCreate = Boolean(demo) || session?.canCreateWorkspace === true;
  const step = canCreate ? requestedStep : 0;
  const renderedStep = useRef(step);

  useEffect(() => {
    if (renderedStep.current === step) return;
    renderedStep.current = step;
    stepContent.current?.focus();
  }, [step]);
  const ownerEmail = demo ? demoOwnerEmail : session?.user.email ?? "";
  const verificationEmail = canCreate ? undefined : session?.user.email ?? registeredEmail;
  const selectedTemplate = data.templates.find((item) => item.key === template);
  const slugAvailable = slugResult?.status === "available" && slugResult.slug === slug.trim();

  function updateOrganization(value: string) {
    setOrganizationName(value);
    if (!demo) saveOrganizationDraft(value);
  }

  function moveTo(next: number) {
    setErrorText(null);
    validation.clear();
    setStep(next);
  }

  const checkSlug = async () => {
    setSlugResult(null);
    if (!branchForm.current || !validation.validate(branchForm.current, { slug: slugError(slug.trim()) }, "slug")) return;
    setBusy(true);
    setErrorText(null);
    try {
      const result = await ports.actions.checkSlug(slug.trim());
      setSlugResult(result);
      if (result.status !== "available") requestAnimationFrame(() => {
        const input = branchForm.current?.querySelector("input#slug");
        if (input instanceof HTMLInputElement) input.focus();
      });
    } catch (error) {
      setSlugResult(null);
      setErrorText(actionErrorMessage(error, "The slug check could not be completed."));
    } finally {
      setBusy(false);
    }
  };

  function continueSetup(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !canCreate) return;
    if (step === 0 && !validation.validate(event.currentTarget, { "org-name": nameError(organizationName) })) return;
    if (step === 1 && !template) {
      setTemplateError(true);
      requestAnimationFrame(() => firstTemplate.current?.focus());
      return;
    }
    if (step === 2 && !validation.validate(event.currentTarget, {
      "branch-name": nameError(branchName),
      slug: slugError(slug.trim()) ?? (slugAvailable ? undefined : slugResult?.message ?? "Check that this slug is available."),
    })) return;
    moveTo(step + 1);
  }

  function organizationField(error?: string, disabled?: boolean) {
    return (
      <Field label="Organization name" htmlFor="org-name" required hint="Use the name people recognize; it can be changed later." error={error}>
        <Input id="org-name" value={organizationName} onChange={(event) => updateOrganization(event.target.value)} disabled={disabled} />
      </Field>
    );
  }

  const provision = async () => {
    if (busy || !canCreate) return;
    if (!template) {
      moveTo(1);
      return;
    }
    if (!slugAvailable) {
      setErrorText("Check the workspace slug and continue only when it is available.");
      setStep(2);
      return;
    }
    setBusy(true);
    setErrorText(null);
    try {
      const result = await ports.actions.provisionTenant({
        organizationName: organizationName.trim(),
        slug: slug.trim(),
        preset: template,
        ownerEmail: ownerEmail.trim(),
        branchName: branchName.trim(),
      });
      if (result.status === "validation_error" || result.status === "denied") {
        setErrorText(result.message);
        if (result.status === "validation_error" && result.fields.includes("slug")) {
          setSlugResult({ status: "taken", slug: slug.trim(), message: "Slug is already taken" });
          setErrorText(null);
          setStep(2);
          requestAnimationFrame(() => {
            const input = branchForm.current?.querySelector("input#slug");
            if (input instanceof HTMLInputElement) input.focus();
          });
        }
        return;
      }
      if (result.status === "created") {
        saveOrganizationDraft("");
        setProvisioned({
          status: "created",
          reference: result.tenantSlug,
          message: result.message,
        });
        return;
      }
      setProvisioned({ status: "queued", reference: result.caseId, message: result.message });
    } catch (error) {
      setErrorText(actionErrorMessage(error, "Workspace creation was not confirmed. Check your workspaces before retrying."));
    } finally {
      setBusy(false);
    }
  };

  if (provisioned) {
    const created = provisioned.status === "created";
    return (
      <div className={styles.page}>
        <PageHeader
          eyebrow="Onboarding"
          title={created ? "Workspace created" : "Provisioning requested"}
          description={
            created
              ? "Your workspace and first branch are ready. You can open them from your workspace list."
              : "The request is queued in the demo. No tenant, email or billing record exists."
          }
        />
        <Card title={created ? t("Workspace {ref}", { ref: provisioned.reference }) : t("Case {ref}", { ref: provisioned.reference })}>
          <Alert tone="success" title={created ? "Created" : "Queued, not created"}>
            {provisioned.message}
          </Alert>

          <div className={styles.actions}>
            {demo ? (
              <ButtonLink href="/onboarding/assisted" variant="secondary">
                Open assisted onboarding view
              </ButtonLink>
            ) : null}
            <ButtonLink href="/account/workspaces" variant="primary">
              Back to workspaces
            </ButtonLink>
          </div>
        </Card>
      </div>
    );
  }

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Self-service onboarding"
        title="Set up a workspace"
        description={demo
          ? "Four steps: organization, template, branch and owner, then trial review. Every value here is synthetic."
          : "Verify the owner’s email, choose a template, and add your first branch."}
        meta={demo ? <Badge tone="info">{t("Trial length proposed: {days} days", { days: demo.trialDays })}</Badge> : undefined}
      />

      <ol className={styles.stepper} aria-label={t("Setup steps")}>
        {data.steps.map((item, index) => (
          <li key={item.id} aria-current={index === step ? "step" : undefined} className={index === step ? styles.stepActive : index < step ? styles.stepDone : styles.step}>
            <span className={styles.stepNumber} aria-hidden="true">
              {index < step ? "✓" : index + 1}
            </span>
            <span>{t(item.label)}</span>
            <span className="visually-hidden">: {index === step ? t("current") : index < step ? t("complete") : t("pending")}</span>
          </li>
        ))}
      </ol>

      {errorText ? <Alert tone="danger">{errorText}</Alert> : null}

      <div className={styles.layout}>
        <Card title={data.steps[step]?.label ?? "Review"}>
          <div ref={stepContent} tabIndex={-1} role="group" aria-label={t(data.steps[step]?.label ?? "Review")}>
          {!demo && sessionStatus === "loading" ? <LoadingState label="Checking your session" /> : null}
          {!demo && sessionStatus === "error" ? (
            <ErrorState code={sessionError?.code ?? "error"} onRetry={() => void refreshSession().catch(() => undefined)} />
          ) : null}
          {!demo && sessionStatus === "ready" && !canCreate && (verificationEmail ? (
            <IdentityVerification key={verificationEmail} initialEmail={verificationEmail}
              organizationName={organizationName.trim()}
              signInHref={session ? undefined : setupSignInHref}
              onContinue={session ? refreshSession : undefined}
              inSetup
            />
          ) : (
            <RegistrationForm organizationError={nameError(organizationName)} onRegistered={(email) => {
              setRegisteredEmail(email);
              requestAnimationFrame(() => stepContent.current?.focus());
            }}>
              {organizationField}
            </RegistrationForm>
          ))}
          {canCreate && step === 0 ? (
            <form noValidate onChange={validation.onChange} onSubmit={continueSetup}>
              <div className={styles.formGrid}>
                {organizationField(validation.errors["org-name"])}
                <Field label="Owner email" htmlFor="owner-email" required hint={demo
                  ? "Owner verification is required before billing. Not sent in this demo."
                  : "The signed-in account becomes the workspace owner."} error={validation.errors["owner-email"]}>
                  <Input id="owner-email" type="email" value={ownerEmail} readOnly={!demo}
                    onChange={(event) => setDemoOwnerEmail(event.target.value)}
                  />
                </Field>
                {demo ? (
                  <Field label="Your relationship" htmlFor="ownership" hint={demo.ownershipOptions.find((option) => option.value === ownership)?.detail}>
                    <Select id="ownership" value={ownership} onChange={(event) => setOwnership(event.target.value)}>
                      {demo.ownershipOptions.map((option) => (
                        <option key={option.value} value={option.value}>{t(option.label)}</option>
                      ))}
                    </Select>
                  </Field>
                ) : null}
              </div>
              <div className={styles.actions}><Button type="submit" variant="primary">Continue</Button></div>
            </form>
          ) : null}

          {step === 1 ? (
            <form noValidate onSubmit={continueSetup}>
            <div className={styles.templateGrid} role="group" aria-label={t("Template")} aria-describedby={templateError ? templateErrorId : undefined}>
              {data.templates.map((item, index) => (
                <button
                  key={item.key}
                  type="button"
                  className={item.key === template ? styles.templateSelected : styles.template}
                  ref={index === 0 ? firstTemplate : undefined}
                  aria-pressed={item.key === template}
                  aria-describedby={templateError ? templateErrorId : undefined}
                  onClick={() => { setTemplate(item.key); setTemplateError(false); }}
                >
                  <span className={styles.templateHead}>
                    <strong>{t(item.label)}</strong>
                    {item.key === template ? <Badge tone="accent">{t("Selected")}</Badge> : null}
                  </span>
                  {item.description ? <span className={styles.text}>{t(item.description)}</span> : null}
                  <span className={styles.terms}>
                    {Object.entries(item.terminology).map(([canonical, label]) => (
                      <span key={canonical}>
                        {t(canonical)}: {t(label)}
                      </span>
                    ))}
                  </span>
                </button>
              ))}
            </div>
            {templateError ? <div id={templateErrorId}><Alert tone="danger">Choose a template.</Alert></div> : null}
            <div className={styles.actions}>
              <Button variant="secondary" className={styles.actionsBack} onClick={() => moveTo(0)}>Back</Button>
              <Button type="submit" variant="primary">Continue</Button>
            </div>
            </form>
          ) : null}

          {step === 2 ? (
            <form ref={branchForm} noValidate onChange={validation.onChange} onSubmit={continueSetup}>
            <div className={styles.formGrid}>
              <Field label="Branch name" htmlFor="branch-name" required hint="A second branch can be added after provisioning." error={validation.errors["branch-name"]}>
                <Input id="branch-name" value={branchName} onChange={(event) => setBranchName(event.target.value)} />
              </Field>
              <Field
                label="Workspace slug"
                htmlFor="slug"
                required
                hint="Lowercase letters, numbers and hyphens. Public storefront URLs use this value."
                error={validation.errors.slug ?? (slugResult && slugResult.status !== "available" ? slugResult.message : undefined)}
              >
                <div className={styles.inline}>
                  <Input
                    id="slug"
                    value={slug}
                    autoCapitalize="none"
                    spellCheck={false}
                    disabled={busy}
                    onChange={(event) => {
                      setSlug(event.target.value.toLowerCase());
                      setSlugResult(null);
                      setErrorText(null);
                    }}
                  />
                  <Button variant="secondary" loading={busy} onClick={() => void checkSlug()}>
                    Check
                  </Button>
                </div>
              </Field>
              {slugResult && (slugResult.status === "available" || slugResult.suggestions?.length) ? (
                <div className={styles.gridFull}>
                  <Alert tone={slugResult.status === "available" ? "success" : "warning"}>
                    {slugResult.status === "available" ? t(slugResult.message) : null}
                    {slugResult.suggestions
                      ? ` ${t("Try: {suggestions}.", { suggestions: slugResult.suggestions.join(", ") })}`
                      : ""}
                  </Alert>
                </div>
              ) : null}
              {demo ? (
                <p className={`${styles.text} ${styles.gridFull}`}>
                  {t("Reserved platform slugs cannot be used. This check is a presentation simulation; the backend must enforce uniqueness atomically.")}
                </p>
              ) : null}
            </div>
            <div className={styles.actions}>
              <Button variant="secondary" className={styles.actionsBack} disabled={busy} onClick={() => moveTo(1)}>Back</Button>
              <Button type="submit" variant="primary" disabled={busy}>Continue</Button>
            </div>
            </form>
          ) : null}

          {step === 3 ? (
            <div className={styles.review}>
              <dl className={styles.reviewGrid}>
                <dt>{t("Organization")}</dt>
                <dd>{organizationName || t("Not set")}</dd>
                <dt>{t("Owner")}</dt>
                <dd>{ownerEmail || t("Not set")}</dd>
                {demo ? (
                  <>
                    <dt>{t("Relationship")}</dt>
                    <dd>{t(demo.ownershipOptions.find((option) => option.value === ownership)?.label ?? "")}</dd>
                  </>
                ) : null}
                <dt>{t("Template")}</dt>
                <dd>{t(selectedTemplate?.label ?? "Not set")}</dd>
                <dt>{t("Branch")}</dt>
                <dd>{branchName}</dd>
                <dt>{t("Slug")}</dt>
                <dd className={styles.code}>{slug}</dd>
                {demo ? (
                  <>
                    <dt>{t("Trial")}</dt>
                    <dd>{t("{days} days · example terms, no charge", { days: demo.trialDays })}</dd>
                  </>
                ) : null}
              </dl>
              {demo ? (
                <Alert tone="warning" title="Not a commitment">
                  Submitting only queues a synthetic case. It does not create a tenant, send email, charge a card or
                  grant any entitlement.
                </Alert>
              ) : null}
              <div className={styles.actions}>
                <Button variant="secondary" className={styles.actionsBack} disabled={busy} onClick={() => moveTo(2)}>Back</Button>
                <Button variant="primary" loading={busy} onClick={() => void provision()}>
                  {demo ? "Queue provisioning" : "Create workspace"}
                </Button>
              </div>
            </div>
          ) : null}
          </div>
        </Card>

        <aside className={styles.aside}>
          <Card title="Before you start">
            <ul className={styles.requirements}>
              {data.requirements.map((requirement) => (
                <li key={requirement}>{t(requirement)}</li>
              ))}
            </ul>
          </Card>
          {demo ? (
            <Alert tone="info" title="What changes with a template">
              Template selection changes default modules and terminology. It never changes permissions or creates a
              separate database model.
            </Alert>
          ) : null}
          <Card title="Already have access?">
            {demo ? <p className={styles.text}>{t("Use a verified invitation instead of creating another workspace.")}</p> : null}
            <ButtonLink href={demo || session ? "/account/workspaces" : setupSignInHref} variant="secondary" fullWidth>
              {demo ? "Open invitations" : session ? "Back to workspaces" : "Sign in"}
            </ButtonLink>
          </Card>
        </aside>
      </div>
    </div>
  );
}
