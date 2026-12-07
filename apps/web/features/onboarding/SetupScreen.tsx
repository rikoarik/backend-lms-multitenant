"use client";

import { useState } from "react";
import { usePorts, useScreenData } from "@/lib/api/context";
import { actionErrorMessage } from "@/lib/api/action-error";
import type { OnboardingSetupPayload, PresetKey, SlugCheckResult } from "@/lib/api/types";
import { Badge, Button, ButtonLink } from "@/components/ui/controls";
import { Card, PageHeader } from "@/components/ui/layout";
import { Alert, ErrorState, LoadingState } from "@/components/ui/states";
import { Field, Input, Select } from "@/components/ui/forms";
import { useT } from "@/lib/i18n/provider";
import styles from "./onboarding.module.css";

export function SetupScreen() {
  const { data, status, error, reload } = useScreenData("ON-02");
  if (status === "loading") return <LoadingState label="Loading setup" />;
  if (status === "error" || !data) {
    return <ErrorState code={error?.code ?? "error"} message={error?.message} onRetry={reload} />;
  }
  return <SetupWizard data={data} />;
}

function SetupWizard({ data }: { data: OnboardingSetupPayload }) {
  const t = useT();
  const ports = usePorts();
  const [step, setStep] = useState(0);
  const [organizationName, setOrganizationName] = useState("");
  const [ownerEmail, setOwnerEmail] = useState("");
  const [ownership, setOwnership] = useState("owner");
  const [template, setTemplate] = useState<PresetKey>(data.defaultTemplate);
  const [slug, setSlug] = useState(data.slugSuggestion);
  const [branchName, setBranchName] = useState(data.branchSeed[0] ?? "Main campus");
  const [slugResult, setSlugResult] = useState<SlugCheckResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [errorText, setErrorText] = useState<string | null>(null);
  const [provisioned, setProvisioned] = useState<{
    status: "queued" | "created";
    reference: string;
    message: string;
  } | null>(null);

  const selectedTemplate = data.templates.find((item) => item.key === template);

  const checkSlug = async () => {
    setBusy(true);
    try {
      setSlugResult(await ports.actions.checkSlug(slug));
    } catch (error) {
      setErrorText(actionErrorMessage(error, "The slug check could not be completed."));
    } finally {
      setBusy(false);
    }
  };

  const canContinue = () => {
    if (step === 0) return organizationName.trim().length >= 3 && ownerEmail.includes("@");
    if (step === 1) return Boolean(template);
    if (step === 2) return branchName.trim().length >= 2 && slugResult?.status === "available";
    return true;
  };

  const provision = async () => {
    if (slugResult?.status !== "available") {
      setErrorText("Check the workspace slug and continue only when it is available.");
      setStep(2);
      return;
    }
    setBusy(true);
    setErrorText(null);
    try {
      const result = await ports.actions.provisionTenant({
        organizationName,
        slug,
        preset: template,
        ownerEmail,
        branchName,
      });
      if (result.status === "validation_error" || result.status === "denied") {
        setErrorText(result.message);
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
      setErrorText(actionErrorMessage(error, "Provisioning could not be requested. Nothing was created."));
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
              ? t("Open the workspace selector to switch into the new tenant. Entitlements, billing and branding arrive with later modules.")
              : t("Production provisioning must be performed by the Go backend with idempotency, owner verification and an audit record. This frontend cannot create a workspace.")}
          </p>
          <div className={styles.actions}>
            <ButtonLink href="/onboarding/assisted" variant="secondary">
              Open assisted onboarding view
            </ButtonLink>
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
        description="Four steps: organization, template, branch and owner, then trial review. Every value here is synthetic."
        meta={<Badge tone="info">{t("Trial length proposed: {days} days", { days: data.trialDays })}</Badge>}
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
                  onChange={(event) => setOrganizationName(event.target.value)}
                  placeholder="e.g. Bina Cendekia Foundation"
                />
              </Field>
              <Field label="Owner email" htmlFor="owner-email" required hint="Owner verification is required before billing. Not sent in this demo.">
                <Input
                  id="owner-email"
                  type="email"
                  value={ownerEmail}
                  onChange={(event) => setOwnerEmail(event.target.value)}
                  placeholder="owner@example.org"
                />
              </Field>
              <Field
                label="Your relationship"
                htmlFor="ownership"
                hint={data.ownershipOptions.find((option) => option.value === ownership)?.detail ?? ""}
              >
                <Select id="ownership" value={ownership} onChange={(event) => setOwnership(event.target.value)}>
                  {data.ownershipOptions.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </Select>
              </Field>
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
                  <span className={styles.text}>{t(item.description)}</span>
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
                    onChange={(event) => {
                      setSlug(event.target.value.toLowerCase());
                      setSlugResult(null);
                    }}
                  />
                  <Button variant="secondary" loading={busy} onClick={() => void checkSlug()}>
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
              <p className={styles.text}>
                {t(
                  "Reserved platform slugs cannot be used. This check is a presentation simulation; the backend must enforce uniqueness atomically.",
                )}
              </p>
            </div>
          ) : null}

          {step === 3 ? (
            <div className={styles.review}>
              <dl className={styles.reviewGrid}>
                <dt>{t("Organization")}</dt>
                <dd>{organizationName || t("Not set")}</dd>
                <dt>{t("Owner")}</dt>
                <dd>{ownerEmail || t("Not set")}</dd>
                <dt>{t("Relationship")}</dt>
                <dd>{t(data.ownershipOptions.find((option) => option.value === ownership)?.label ?? "")}</dd>
                <dt>{t("Template")}</dt>
                <dd>{t(selectedTemplate?.label ?? template)}</dd>
                <dt>{t("Branch")}</dt>
                <dd>{branchName}</dd>
                <dt>{t("Slug")}</dt>
                <dd className={styles.code}>{slug}</dd>
                <dt>{t("Trial")}</dt>
                <dd>{t("{days} days · example terms, no charge", { days: data.trialDays })}</dd>
              </dl>
              <Alert tone="warning" title="Not a commitment">
                Submitting only queues a synthetic case. It does not create a tenant, send email, charge a card or
                grant any entitlement.
              </Alert>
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
                disabled={!canContinue()}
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
                Queue provisioning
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
          <Alert tone="info" title="What changes with a template">
            Template selection changes default modules and terminology. It never changes permissions or creates a
            separate database model.
          </Alert>
          <Card title="Already have access?">
            <p className={styles.text}>{t("Use a verified invitation instead of creating another workspace.")}</p>
            <ButtonLink href="/account/workspaces" variant="secondary" fullWidth>
              Open invitations
            </ButtonLink>
          </Card>
        </aside>
      </div>
    </div>
  );
}
