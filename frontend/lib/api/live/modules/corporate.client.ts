/**
 * Typed calls for Corporate training + Community.
 *
 * Owner: Team Sectors. Same rule as `sectors.client.ts`: keep the DTOs
 * byte-faithful to the Go handlers in
 * `internal/corporate/transport/http` and `internal/community/transport/http`
 * plus `shared/contracts/openapi/v1.yaml`. `live/client.ts` is not touched.
 *
 * The corporate and community overview responses carry no `scope` block; the
 * adapter resolves scope from the verified session membership.
 */
import { api } from "../client";

export interface CorporateProgramDTO {
  id: string;
  name: string;
  description: string;
  state: string;
  createdAt: string;
}

export interface CorporateCompetencyDTO {
  id: string;
  code: string;
  name: string;
  description: string;
  scaleMin: number;
  scaleMax: number;
  createdAt: string;
}

export interface CorporatePathItemDTO {
  sequence: number;
  title: string;
  courseId?: string;
  required: boolean;
}

export interface CorporatePathDTO {
  id: string;
  programId: string;
  name: string;
  description: string;
  validityDays: number;
  state: string;
  items: CorporatePathItemDTO[];
  createdAt: string;
}

export interface CorporateAssignmentDTO {
  id: string;
  pathId: string;
  learnerUserId: string;
  learnerName: string;
  groupId?: string;
  dueAt: string;
  state: string;
  completedAt?: string;
  extendedAt?: string;
  extensionReason?: string;
  createdAt: string;
  completionPercent: number;
  compliance: string;
  validityExpiresAt?: string;
}

/** `GET /corporate/overview` — bare object, no `scope` block. */
export interface CorporateOverviewDTO {
  programs: CorporateProgramDTO[];
  competencies: CorporateCompetencyDTO[];
  paths: CorporatePathDTO[];
  assignments: CorporateAssignmentDTO[];
}

export interface CorporateEvidenceDTO {
  id: string;
  competencyId: string;
  learnerId: string;
  learnerName: string;
  score: number;
  source: string;
  note?: string;
  assessedBy?: string;
  createdAt: string;
}

// ---------------------------------------------------------------------------
// Community
// ---------------------------------------------------------------------------

export interface CommunitySettingsDTO {
  leaderboardOptInEnabled: boolean;
  requireGuardianConsent: boolean;
  maxPostLength: number;
  postsPerHour: number;
  updatedAt?: string;
}

export interface CommunityGroupDTO {
  id: string;
  name: string;
  description: string;
  joinPolicy: string;
  visibility: string;
  state: string;
  createdAt: string;
}

export interface CommunityMemberDTO {
  groupId: string;
  userId: string;
  userName: string;
  role: string;
  state: string;
  expiresAt?: string;
  joinedAt: string;
  hasConsent: boolean;
}

export interface CommunityPostDTO {
  id: string;
  groupId: string;
  authorUserId: string;
  authorName: string;
  parentId?: string;
  body: string;
  state: string;
  createdAt: string;
}

export interface CommunityEventDTO {
  id: string;
  groupId: string;
  title: string;
  description: string;
  startsAt: string;
  endsAt: string;
  location: string;
  state: string;
  createdAt: string;
}

export interface CommunityReportDTO {
  id: string;
  targetType: string;
  targetId: string;
  reporterUserId: string;
  reasonCode: string;
  note?: string;
  state: string;
  resolutionAction?: string;
  createdAt: string;
}

export interface CommunityActionDTO {
  id: string;
  reportId?: string;
  targetType: string;
  targetId: string;
  action: string;
  reason?: string;
  createdAt: string;
}

/** `GET /community/overview` — bare object, no `scope` block. */
export interface CommunityOverviewDTO {
  settings: CommunitySettingsDTO;
  groups: CommunityGroupDTO[];
  events: CommunityEventDTO[];
  myMembership: CommunityMemberDTO[];
  consent?: {
    id: string;
    userId: string;
    policy: string;
    granted: boolean;
    createdAt: string;
    revokedAt?: string;
  };
}

const base = (slug: string) => `/tenants/${encodeURIComponent(slug)}`;

export type CommunityReportState = "open" | "resolved" | "dismissed";

export const corporateApi = {
  overview: (slug: string) => api.get<CorporateOverviewDTO>(`${base(slug)}/corporate/overview`),
  evidence: (slug: string, filter?: { learnerId?: string; competencyId?: string }) => {
    const params = new URLSearchParams();
    if (filter?.learnerId) params.set("learnerId", filter.learnerId);
    if (filter?.competencyId) params.set("competencyId", filter.competencyId);
    const query = params.toString();
    return api.get<CorporateEvidenceDTO[]>(
      `${base(slug)}/corporate/evidence${query ? `?${query}` : ""}`,
    );
  },

  communityOverview: (slug: string) => api.get<CommunityOverviewDTO>(`${base(slug)}/community/overview`),
  communityPosts: (slug: string, groupId: string, limit?: number) =>
    api.get<CommunityPostDTO[]>(
      `${base(slug)}/community/groups/${encodeURIComponent(groupId)}/posts${limit ? `?limit=${limit}` : ""}`,
    ),
  communityReports: (slug: string, state: CommunityReportState) =>
    api.get<CommunityReportDTO[]>(`${base(slug)}/community/reports?state=${state}`),
  createCommunityReport: (
    slug: string,
    input: { targetType: string; targetId: string; reasonCode: string; note?: string },
  ) => api.post<CommunityReportDTO>(`${base(slug)}/community/reports`, input),
  moderateCommunity: (
    slug: string,
    input: {
      reportId?: string;
      targetType: string;
      targetId: string;
      groupId?: string;
      action: string;
      reason: string;
    },
  ) => api.post<CommunityActionDTO>(`${base(slug)}/community/moderation`, input),
};
