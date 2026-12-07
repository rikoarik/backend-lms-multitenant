"use client";

import { useState } from "react";
import { useApp, usePorts, useScreenData } from "@/lib/api/context";
import { actionErrorMessage } from "@/lib/api/action-error";
import type { OnboardingSetupPayload, PresetKey, SlugCheckResult } from "@/lib/api/types";
import { Badge, Button, ButtonLink } from "@/components/ui/controls";
import { Card, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { Field, Input, Select } from "@/components/ui/forms";
import { useT } from "@/lib/i18n/provider";
import styles from "./onboarding.module.css";

export function SetupScreen() {
  const { isDemo, session, sessionStatus, sessionError, refreshSession } = useApp();
  if (!isDemo && sessionStatus === "loading") return <LoadingState label="Loading setup" />;
  if (!isDemo && sessionStatus === "error") {
    return (
      <ErrorState code={sessionError?.code ?? "error"} onRetry={() => void refreshSession().catch(() => undefined)} />
    );
  }
  if (!isDemo && !session) {
    return (
      <Card title="Sign in to continue" description="Sign in to create a workspace for your account.">
        <ButtonLink href="/auth/sign-in" variant="primary">Sign in</ButtonLink>
      </Card>
    );
  }
  return <SetupLoader />;
}

function SetupLoader() {
  const { data, status, error, reload } = useScreenData("ON-02");
  if (status === "loading") return <LoadingState label="Loading setup" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  if (data.mode === "live" && !data.canCreate) {
    return <ErrorState code="denied" message="Your account cannot create a workspace." />;
  }
  return <SetupWizard data={data} />;
}

function SetupWizard({ data }: { data: OnboardingSetupPayload }) {
  const t = useT();
  const ports = usePorts();
  const demo = data.mode === "demo" ? data : null;
  const [step, setStep] = useState(0);
  const [organizationName, setOrganizationName] = useState("");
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

  const ownerEmail = data.mode === "live" ? data.ownerEmail : demoOwnerEmail;
  const selectedTemplate = data.templates.find((item) => item.key === template);
  const slugAvailable = slugResult?.status === "available" && slugResult.slug === slug.trim();

  const checkSlug = async () => {
    setBusy(true);
    setErrorText(null);
    try {
      setSlugResult(await ports.actions.checkSlug(slug.trim()));
    } catch (error) {
      setSlugResult(null);
      setErrorText(actionErrorMessage(error, "The slug check could not be completed."));
    } finally {
      setBusy(false);
    }
  };

  const canContinue = () => {
    if (step === 0) return organizationName.trim().length >= 2 && ownerEmail.includes("@");
    if (step === 1) return Boolean(template);
    if (step === 2) return branchName.trim().length >= 2 && slugAvailable;
    return true;
  };

  const provision = async () => {
    if (!template) {
      setStep(1);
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
          setSlugResult(null);
          setStep(2);
        }
        return;
      }
      if (result.status === "created") {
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
              ? "The Go API created the tenant, your owner membership and the first branch in one transaction."
              : "The request is queued in the demo. No tenant, email or billing record exists."
          }
        />
        <Card title={created ? t("Workspace {ref}", { ref: provisioned.reference }) : t("Case {ref}", { ref: provisioned.reference })}>
          <Alert tone="success" title={created ? "Created" : "Queued, not created"}>
            {provisioned.message}
          </Alert>
          <p className={styles.text}>
            {created
              ? t("Open your workspaces to select the new workspace.")
              : t("Production provisioning must be performed by the Go backend with idempotency, owner verification and an audit record. This frontend cannot create a workspace.")}
          </p>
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
          : "Choose a template, add your first branch, and review the workspace details."}
        meta={demo ? <Badge tone="info">{t("Trial length proposed: {days} days", { days: demo.trialDays })}</Badge> : undefined}
      />

      <ol className={styles.stepper} aria-label={t("Setup steps")}>
        {data.steps.map((item, index) => (
          <li key={item.id} className={index === step ? styles.stepActive : index < step ? styles.stepDone : styles.step}>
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
        <Card title={data.steps[step]?.label ?? "Review"} description="Required fields are validated before continuing.">
          {step === 0 ? (
            <div className={styles.formGrid}>
              <Field label="Organization name" htmlFor="org-name" required hint="Use the name people recognize; it can be changed later.">
                <Input
                  id="org-name"
                  value={organizationName}
                  maxLength={200}
                  onChange={(event) => setOrganizationName(event.target.value)}
                  placeholder="e.g. Bina Cendekia Foundation"
                />
              </Field>
              <Field label="Owner email" htmlFor="owner-email" required hint={demo
                ? "Owner verification is required before billing. Not sent in this demo."
                : "The signed-in account becomes the workspace owner."}>
                <Input
                  id="owner-email"
                  type="email"
                  value={ownerEmail}
                  readOnly={!demo}
                  onChange={(event) => setDemoOwnerEmail(event.target.value)}
                  placeholder="owner@example.org"
                />
              </Field>
              {demo ? (
                <Field
                  label="Your relationship"
                  htmlFor="ownership"
                  hint={demo.ownershipOptions.find((option) => option.value === ownership)?.detail ?? ""}
                >
                  <Select id="ownership" value={ownership} onChange={(event) => setOwnership(event.target.value)}>
                    {demo.ownershipOptions.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </Select>
                </Field>
              ) : null}
            </div>
          ) : null}

          {step === 1 ? (
            <div className={styles.templateGrid}>
              {data.templates.map((item) => (
                <button
                  key={item.key}
                  type="button"
                  className={item.key === template ? styles.templateSelected : styles.template}
                  aria-pressed={item.key === template}
                  onClick={() => setTemplate(item.key)}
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
          ) : null}

          {step === 2 ? (
            <div className={styles.formGrid}>
              <Field label="Branch name" htmlFor="branch-name" required hint="A second branch can be added after provisioning.">
                <Input id="branch-name" value={branchName} onChange={(event) => setBranchName(event.target.value)} />
              </Field>
              <Field
                label="Workspace slug"
                htmlFor="slug"
                required
                hint="Lowercase letters, numbers and hyphens. Public storefront URLs use this value."
                error={slugResult && slugResult.status !== "available" ? slugResult.message : undefined}
              >
                <div className={styles.inline}>
                  <Input
                    id="slug"
                    invalid={Boolean(slugResult && slugResult.status !== "available")}
                    value={slug}
                    disabled={busy}
                    onChange={(event) => {
                      setSlug(event.target.value.toLowerCase());
                      setSlugResult(null);
                      setErrorText(null);
                    }}
                  />
                  <Button variant="secondary" loading={busy} disabled={!slug.trim()} onClick={() => void checkSlug()}>
                    Check
                  </Button>
                </div>
              </Field>
              {slugResult ? (
                <Alert tone={slugResult.status === "available" ? "success" : "warning"}>
                  {t(slugResult.message)}
                  {slugResult.suggestions
                    ? ` ${t("Try: {suggestions}.", { suggestions: slugResult.suggestions.join(", ") })}`
                    : ""}
                </Alert>
              ) : null}
              {demo ? (
                <p className={styles.text}>
                  {t("Reserved platform slugs cannot be used. This check is a presentation simulation; the backend must enforce uniqueness atomically.")}
                </p>
              ) : null}
            </div>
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
            </div>
          ) : null}

          <div className={styles.actions}>
            <Button variant="secondary" onClick={() => setStep((value) => Math.max(0, value - 1))} disabled={step === 0 || busy}>
              Back
            </Button>
            {step < 3 ? (
              <Button
                variant="primary"
                onClick={() => setStep((value) => Math.min(3, value + 1))}
                disabled={busy || !canContinue()}
                disabledReason={
                  canContinue()
                    ? undefined
                    : step === 2
                      ? "Check the slug and continue only when it is available."
                      : "Complete the required fields in this step."
                }
              >
                Continue
              </Button>
            ) : (
              <Button variant="primary" loading={busy} onClick={() => void provision()}>
                {demo ? "Queue provisioning" : "Create workspace"}
              </Button>
            )}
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
            <ButtonLink href="/account/workspaces" variant="secondary" fullWidth>
              {demo ? "Open invitations" : "Back to workspaces"}
            </ButtonLink>
          </Card>
        </aside>
      </div>
    </div>
  );
}
