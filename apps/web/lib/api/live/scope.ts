/**
 * Scope mappers shared by every domain adapter.
 *
 * The Go API sends a `scope` block on every tenant-scoped response
 * (`{tenantName, slug, preset, lifecycle, role}`). Two view models consume it:
 * `LearningScopeVM` (module workspaces) and `LearnerScopeVM` (learner views).
 * Keeping the mapping here means every team renders the same role label, branch
 * scope and grant set instead of each inventing its own.
 */
import type {
  LearnerScopeVM,
  LearningScopeVM,
  MembershipVM,
  PresetKey,
  RoleKey,
  SessionVM,
  TenantLifecycle,
} from "../types";
import { humanize } from "./shared";

export interface ScopeDTO {
  tenantName: string;
  slug: string;
  preset: string;
  lifecycle: string;
  role: string;
}

export function learningGrants(roles: RoleKey[]): LearningScopeVM["grants"] {
  const owner = roles.includes("owner");
  const admin = roles.includes("admin");
  const branchAdmin = roles.includes("branch_admin");
  const instructor = roles.includes("instructor");
  const evaluator = roles.includes("evaluator");
  const full = owner || admin;
  const teaching = full || branchAdmin || instructor;
  return {
    author: teaching,
    publish: teaching,
    offerings: teaching,
    enrollments: teaching,
    questionBank: teaching,
    assessments: teaching,
    assignments: teaching,
    evaluation: teaching || evaluator,
    grades: teaching || evaluator,
    gradesPublish: teaching || evaluator,
    calendar: teaching,
    media: teaching,
    certificates: full,
    teach: teaching || evaluator,
  };
}

export function mapLearningScope(
  dto: ScopeDTO,
  session: SessionVM,
  membership: MembershipVM,
): LearningScopeVM {
  const branch = membership.branches.find((item) => item.id === session.activeBranchId);
  return {
    tenantName: dto.tenantName || membership.tenantName,
    slug: dto.slug || membership.slug,
    preset: (dto.preset || membership.preset) as PresetKey,
    lifecycle: (dto.lifecycle || membership.lifecycle) as TenantLifecycle,
    roleLabel: humanize(dto.role || "member"),
    branchLabel: branch ? branch.name : "All permitted branches",
    branchScope: branch ? "single" : "all",
    scopeNotice: branch
      ? `Branch scope: ${branch.name} only. Courses, rosters and submissions from other branches are not returned, and the scope never widens your role.`
      : undefined,
    grants: learningGrants([dto.role as RoleKey]),
  };
}

export function mapLearnerScope(
  dto: ScopeDTO,
  session: SessionVM,
  membership: MembershipVM,
): LearnerScopeVM {
  const branch = membership.branches.find((item) => item.id === session.activeBranchId);
  return {
    tenantName: dto.tenantName || membership.tenantName,
    slug: dto.slug || membership.slug,
    preset: (dto.preset || membership.preset) as PresetKey,
    lifecycle: (dto.lifecycle || membership.lifecycle) as TenantLifecycle,
    roleLabel: humanize(dto.role || "learner"),
    branchLabel: branch ? branch.name : "All branches",
    // Provisional app defaults; recorded in ADR-003. Not tenant business data.
    locale: "id",
    timeZone: "Asia/Jakarta",
  };
}
