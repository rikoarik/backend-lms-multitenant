import type {
  AccountProfilePayload,
  ActivationChecklistPayload,
  AnnouncementInput,
  AssessmentRulesInput,
  AssessmentsPayload,
  AssignmentInput,
  AssignmentsPayload,
  AssistedOnboardingPayload,
  AuditPayload,
  AuthPayload,
  BillingPayload,
  BranchInput,
  BranchesPayload,
  BrandingInput,
  BrandingPayload,
  BrandingSaveResult,
  BuilderPayload,
  CalendarPayload,
  CertificateInput,
  EnrollOfferingInput,
  ExamAccommodationInput,
  ExamDecisionInput,
  ExamIncidentsPayload,
  ExamSessionsPayload,
  ScheduleExamSessionInput,
  LearnerAttemptPayload,
  MarkNotificationReadInput,
  NotificationPreferenceInput,
  SaveLearnerAssignmentInput,
  SubmitAttemptInput,
  LearnerAssignmentPayload,
  LearnerCertificatesPayload,
  LearnerHomePayload,
  LearnerNotificationsPayload,
  LearnerOfferingPayload,
  LearnerProgressPayload,
  LearnerResultPayload,
  LearnerSchedulePayload,
  LessonPlayerPayload,
  MyLearningPayload,
  VerificationPayload,
  CertificatesPayload,
  CourseCatalogPayload,
  CourseDraftInput,
  CourseVersionsPayload,
  EnrollmentInput,
  EnrollmentsPayload,
  EvaluationPayload,
  GradeInput,
  GradebookPayload,
  ImportMembersInput,
  InvitationResult,
  InviteMemberInput,
  LearningMutationResult,
  MarketingPayload,
  MediaPayload,
  MediaUploadInput,
  MembersPayload,
  MembershipVM,
  ModulesPayload,
  OfferingInput,
  OfferingsPayload,
  OnboardingSetupPayload,
  PasswordResetResult,
  PlatformBillingPayload,
  PlatformChangeInput,
  PlatformChangeResult,
  PlatformModulesPayload,
  PlatformOverviewPayload,
  PlatformPlansPayload,
  PlatformSettingsPayload,
  PlatformSupportPayload,
  PlatformTenantsPayload,
  PlatformUsagePayload,
  PlatformWhiteLabelPayload,
  PortErrorCode,
  LegalHoldCreateInput,
  LegalHoldRevokeInput,
  SupportTicketCloseInput,
  SupportTicketCreateInput,
  SupportTicketReplyInput,
  PrivacyExecuteInput,
  PrivacyPayload,
  PrivacyVerifyInput,
  ProvisionResult,
  PublishCourseVersionInput,
  PublishGradesInput,
  QuestionBankPayload,
  RecoveryPayload,
  Scenario,
  SessionVM,
  RegisterInput,
  RegisterResult,
  SignInInput,
  SignInResult,
  SlugCheckResult,
  SystemStatePayload,
  TeachOverviewPayload,
  TenantChangeInput,
  TenantMutationResult,
  TenantOverviewPayload,
  UsagePayload,
  UserVM,
  VerifyMfaResult,
  WhiteLabelPayload,
  WhiteLabelSubmitInput,
  WorkspaceMode,
  WorkspacesPayload,
  RolesPayload,
  AITutorPayload,
  AIAuthoringPayload,
  AIReviewPayload,
  AISettingsPayload,
  LiveLobbyPayload,
  LiveReplayPayload,
  LiveReviewPayload,
  LiveRoomPayload,
  LiveSessionsPayload,
  CheckoutInput,
  RefreshCheckoutInput,
  CheckoutPayload,
  CommerceOpsPayload,
  CommerceReportPayload,
  CorrectAttendanceInput,
  ExportCommerceInput,
  ListingManagerPayload,
  MyOrdersPayload,
  GuardianPortalPayload,
  HeAcademicPayload,
  HeGradesPayload,
  HeOfferingsPayload,
  LockHeGradesInput,
  PublishReportCardInput,
  RevokeGuardianLinkInput,
  SchoolAcademicPayload,
  SchoolAttendanceInput,
  SchoolAttendancePayload,
  SchoolGuardiansPayload,
  SchoolReportCardsPayload,
  SchoolRosterPayload,
  SchoolTuitionPayload,
  CommunityAchievementsPayload,
  CommunityFeedPayload,
  CommunityGroupsPayload,
  CommunityModerationPayload,
  CorporateAssignmentsPayload,
  CorporateCompetenciesPayload,
  CorporateGroupsPayload,
  SupervisorTeamPayload,
  ReportPostInput,
  ModerationDecisionInput,
  ComplianceOverrideInput,
  RefundInput,
  RefundResult,
  SaveListingInput,
  StorefrontPayload,
  SendTutorInput,
  StopTutorInput,
  RunAuthoringInput,
  InsertDraftInput,
  DecideSuggestionInput,
  ReportCatalogPayload,
  ExportJobsPayload,
  ImportMappingPayload,
  IntegrationsPayload,
  AutomationRulesPayload,
  AutomationRunsPayload,
  RequestExportInput,
  ToggleAutomationInput,
} from "./types";

/**
 * Screens implemented so far. Grows per FE package; each key has a precise payload type.
 * The full 96-family route registry is separate (`lib/screens.ts`).
 */
export interface ScreenPayloads {
  "SY-01": SystemStatePayload;
  "SY-02": RecoveryPayload;
  "AU-01": AuthPayload;
  "AU-02": AccountProfilePayload;
  "AU-03": WorkspacesPayload;
  "ON-01": MarketingPayload;
  "ON-02": OnboardingSetupPayload;
  "ON-03": AssistedOnboardingPayload;
  "ON-04": ActivationChecklistPayload;
  "TN-01": TenantOverviewPayload;
  "TN-02": BranchesPayload;
  "TN-03": MembersPayload;
  "TN-04": RolesPayload;
  "TN-05": BrandingPayload;
  "TN-06": ModulesPayload;
  "TN-07": BillingPayload;
  "TN-08": UsagePayload;
  "TN-09": PrivacyPayload;
  "TN-10": AuditPayload;
  "TN-11": WhiteLabelPayload;
  "PL-01": PlatformOverviewPayload;
  "PL-02": PlatformTenantsPayload;
  "PL-03": PlatformPlansPayload;
  "PL-04": PlatformModulesPayload;
  "PL-05": PlatformBillingPayload;
  "PL-06": PlatformUsagePayload;
  "PL-07": PlatformSupportPayload;
  "PL-08": PlatformWhiteLabelPayload;
  "PL-09": PlatformSettingsPayload;
  "LR-01": CourseCatalogPayload;
  "LR-02": BuilderPayload;
  "LR-03": CourseVersionsPayload;
  "LR-04": OfferingsPayload;
  "LR-05": EnrollmentsPayload;
  "LR-06": QuestionBankPayload;
  "LR-07": AssessmentsPayload;
  "LR-08": AssignmentsPayload;
  "LR-09": EvaluationPayload;
  "LR-10": GradebookPayload;
  "LR-11": CalendarPayload;
  "LR-12": MediaPayload;
  "LR-13": CertificatesPayload;
  "LR-14": TeachOverviewPayload;
  "LE-01": LearnerHomePayload;
  "LE-02": MyLearningPayload;
  "LE-03": LearnerOfferingPayload;
  "LE-04": LessonPlayerPayload;
  "LE-05": LearnerSchedulePayload;
  "LE-06": LearnerAttemptPayload;
  "LE-07": LearnerResultPayload;
  "LE-08": LearnerAssignmentPayload;
  "LE-09": LearnerProgressPayload;
  "LE-10": LearnerCertificatesPayload;
  "LE-11": LearnerNotificationsPayload;
  "LE-12": VerificationPayload;
  "EX-01": ExamSessionsPayload;
  "EX-02": ExamIncidentsPayload;
  "AI-01": AITutorPayload;
  "AI-02": AIAuthoringPayload;
  "AI-03": AIReviewPayload;
  "AI-04": AISettingsPayload;
  "LV-01": LiveSessionsPayload;
  "LV-02": LiveLobbyPayload;
  "LV-03": LiveRoomPayload;
  "LV-04": LiveReviewPayload;
  "LV-05": LiveReplayPayload;
  "CO-01": StorefrontPayload;
  "CO-02": CheckoutPayload;
  "CO-03": MyOrdersPayload;
  "CO-04": ListingManagerPayload;
  "CO-05": CommerceOpsPayload;
  "CO-06": CommerceReportPayload;
  "SC-01": SchoolAcademicPayload;
  "SC-02": SchoolRosterPayload;
  "SC-03": SchoolAttendancePayload;
  "SC-04": SchoolReportCardsPayload;
  "SC-05": SchoolGuardiansPayload;
  "SC-06": SchoolTuitionPayload;
  "SC-07": GuardianPortalPayload;
  "HE-01": HeAcademicPayload;
  "HE-02": HeOfferingsPayload;
  "HE-03": HeGradesPayload;
  "CP-01": CorporateGroupsPayload;
  "CP-02": CorporateAssignmentsPayload;
  "CP-03": CorporateCompetenciesPayload;
  "CP-04": SupervisorTeamPayload;
  "CM-01": CommunityFeedPayload;
  "CM-02": CommunityGroupsPayload;
  "CM-03": CommunityAchievementsPayload;
  "CM-04": CommunityModerationPayload;
  "RP-01": ReportCatalogPayload;
  "RP-02": ExportJobsPayload;
  "IN-01": IntegrationsPayload;
  "IN-02": ImportMappingPayload;
  "AT-01": AutomationRulesPayload;
  "AT-02": AutomationRunsPayload;
}

export type ScreenId = keyof ScreenPayloads;

export interface ScreenQuery {
  tenantSlug?: string;
  id?: string;
  secondId?: string;
  reason?: string;
  filter?: string;
  tab?: string;
}

export interface SessionPort {
  get(): Promise<SessionVM | null>;
  switchTenant(tenantId: string): Promise<SessionVM>;
  switchBranch(branchId: string | "all"): Promise<SessionVM>;
  switchMode(mode: WorkspaceMode): Promise<SessionVM>;
  refresh(): Promise<SessionVM | null>;
}

export interface ScreenDataPort {
  get<K extends ScreenId>(screen: K, query?: ScreenQuery): Promise<ScreenPayloads[K]>;
}

export interface DemoIdentityVM {
  id: string;
  name: string;
  email: string;
  persona: string;
}

/**
 * Demo harness controls. Present only in the local demo runtime; production builds must not
 * expose identity/scenario switching. Never imported by feature screens.
 */
export interface DemoControlPort {
  identities(): Promise<DemoIdentityVM[]>;
  switchIdentity(userId: string): Promise<SessionVM>;
  getScenario(): Scenario;
  setScenario(scenario: Scenario): void;
}

export interface ActionPort {
  registerAccount(input: RegisterInput): Promise<RegisterResult>;
  startSignIn(input: SignInInput): Promise<SignInResult>;
  verifyMfa(input: { challengeId: string; code: string }): Promise<VerifyMfaResult>;
  requestEmailVerification(input: { email: string }): Promise<void>;
  confirmEmailVerification(input: { token: string }): Promise<"done" | "invalid_token">;
  requestPasswordReset(input: { email: string }): Promise<PasswordResetResult>;
  completePasswordReset(input: { token: string; password: string; confirm: string }): Promise<PasswordResetResult>;
  updatePreferences(input: {
    locale: "id" | "en";
    timeZone: string;
    emailNotifications: boolean;
    productUpdates: boolean;
  }): Promise<{ status: "saved" | "error"; message: string }>;
  revokeSession(input: { sessionId: string }): Promise<{ status: "revoked" | "error"; message: string }>;
  requestAccountExport(): Promise<{ status: "queued" | "error"; message: string }>;
  verifyPrivacyRequest(input: PrivacyVerifyInput): Promise<TenantMutationResult>;
  executePrivacyRequest(input: PrivacyExecuteInput): Promise<TenantMutationResult>;
  createLegalHold(input: LegalHoldCreateInput): Promise<TenantMutationResult>;
  revokeLegalHold(input: LegalHoldRevokeInput): Promise<TenantMutationResult>;
  createSupportTicket(input: SupportTicketCreateInput): Promise<TenantMutationResult>;
  replySupportTicket(input: SupportTicketReplyInput): Promise<TenantMutationResult>;
  closeSupportTicket(input: SupportTicketCloseInput): Promise<TenantMutationResult>;
  submitWhiteLabel(input: WhiteLabelSubmitInput): Promise<TenantMutationResult>;
  requestAccountDeletion(input: { confirmation: string }): Promise<{
    status: "scheduled" | "recorded" | "error";
    message: string;
  }>;
  acceptInvitation(invitationId: string): Promise<InvitationResult>;
  declineInvitation(invitationId: string): Promise<InvitationResult>;
  checkSlug(slug: string): Promise<SlugCheckResult>;
  provisionTenant(input: {
    organizationName: string;
    slug: string;
    preset: string;
    ownerEmail: string;
    branchName: string;
  }): Promise<ProvisionResult>;
  toggleChecklistItem(itemId: string): Promise<{ status: "updated" | "blocked"; message: string }>;
  saveBranch(input: BranchInput): Promise<TenantMutationResult>;
  inviteMember(input: InviteMemberInput): Promise<TenantMutationResult>;
  importMembers(input: ImportMembersInput): Promise<TenantMutationResult>;
  saveBranding(input: BrandingInput, signal?: AbortSignal): Promise<BrandingSaveResult>;
  requestTenantChange(input: TenantChangeInput): Promise<TenantMutationResult>;
  requestPlatformChange(input: PlatformChangeInput): Promise<PlatformChangeResult>;
  saveCourseDraft(input: CourseDraftInput): Promise<LearningMutationResult>;
  publishCourseVersion(input: PublishCourseVersionInput): Promise<LearningMutationResult>;
  saveOffering(input: OfferingInput): Promise<LearningMutationResult>;
  enrollMember(input: EnrollmentInput): Promise<LearningMutationResult>;
  saveAssessmentRules(input: AssessmentRulesInput): Promise<LearningMutationResult>;
  saveAssignment(input: AssignmentInput): Promise<LearningMutationResult>;
  gradeSubmission(input: GradeInput): Promise<LearningMutationResult>;
  publishGrades(input: PublishGradesInput): Promise<LearningMutationResult>;
  saveAnnouncement(input: AnnouncementInput): Promise<LearningMutationResult>;
  publishAnnouncement(input: { tenantSlug: string; announcementId: string }): Promise<LearningMutationResult>;
  requestMediaUpload(input: MediaUploadInput): Promise<LearningMutationResult>;
  issueCertificate(input: CertificateInput): Promise<LearningMutationResult>;
  enrollInOffering(input: EnrollOfferingInput): Promise<LearningMutationResult>;
  completeLesson(input: { offeringId: string; lessonId: string }): Promise<LearningMutationResult>;
  startAttempt(input: { assessmentId: string }): Promise<LearningMutationResult>;
  saveAttempt(input: SubmitAttemptInput): Promise<LearningMutationResult>;
  submitAttempt(input: SubmitAttemptInput): Promise<LearningMutationResult>;
  saveLearnerAssignment(input: SaveLearnerAssignmentInput): Promise<LearningMutationResult>;
  updateNotificationPreference(input: NotificationPreferenceInput): Promise<LearningMutationResult>;
  markNotificationRead(input: MarkNotificationReadInput): Promise<LearningMutationResult>;
  setLiveParticipationConsent(input: { tenantSlug: string; sessionId: string; granted: boolean }): Promise<LearningMutationResult>;
  scheduleExamSession(input: ScheduleExamSessionInput): Promise<LearningMutationResult>;
  decideExamIncident(input: ExamDecisionInput): Promise<LearningMutationResult>;
  grantExamAccommodation(input: ExamAccommodationInput): Promise<LearningMutationResult>;
  signOut(): Promise<{ status: "signed_out" }>;

  sendTutorMessage(input: SendTutorInput): Promise<LearningMutationResult>;
  stopTutorMessage(input: StopTutorInput): Promise<LearningMutationResult>;
  runAuthoringJob(input: RunAuthoringInput): Promise<LearningMutationResult>;
  insertDraft(input: InsertDraftInput): Promise<LearningMutationResult>;
  decideSuggestion(input: DecideSuggestionInput): Promise<LearningMutationResult>;
  updateAIProvider(input: { providerId: string; enabled: boolean }): Promise<LearningMutationResult>;
  updateAIRetention(input: { days: number; tenantSlug?: string }): Promise<LearningMutationResult>;
  updateAIConsent(input: { granted: boolean }): Promise<LearningMutationResult>;
  correctAttendance(input: CorrectAttendanceInput): Promise<LearningMutationResult>;
  submitCheckout(input: CheckoutInput): Promise<LearningMutationResult>;
  refreshCheckoutStatus(input: RefreshCheckoutInput): Promise<LearningMutationResult>;
  reQuoteCheckout(input: { listingId: string; tenantSlug?: string }): Promise<LearningMutationResult>;
  requestRefund(input: RefundInput): Promise<RefundResult>;
  saveListingPrice(input: SaveListingInput): Promise<LearningMutationResult>;
  exportCommerceReport(input: ExportCommerceInput): Promise<LearningMutationResult>;
  correctSchoolAttendance(input: SchoolAttendanceInput): Promise<LearningMutationResult>;
  publishReportCard(input: PublishReportCardInput): Promise<LearningMutationResult>;
  revokeGuardianLink(input: RevokeGuardianLinkInput): Promise<LearningMutationResult>;
  lockHeGrades(input: LockHeGradesInput): Promise<LearningMutationResult>;
  reportCommunityPost(input: ReportPostInput): Promise<LearningMutationResult>;
  decideModerationItem(input: ModerationDecisionInput): Promise<LearningMutationResult>;
  overrideCompliance(input: ComplianceOverrideInput): Promise<LearningMutationResult>;
  requestReportExport(input: RequestExportInput): Promise<LearningMutationResult>;
  toggleAutomationRule(input: ToggleAutomationInput): Promise<LearningMutationResult>;
}
export interface AppPorts {
  session: SessionPort;
  data: ScreenDataPort;
  actions: ActionPort;
  demo?: DemoControlPort;
}

export interface AppRuntime {
  ports: AppPorts;
  demo: boolean;
}

export function isPortFailure(error: unknown): error is { code: PortErrorCode; message: string } {
  return typeof error === "object" && error !== null && "code" in error && "message" in error;
}

export type { MembershipVM, UserVM };
