/**
 * Typed calls for the Commerce + Live modules (CO-01..06, LV-01..05).
 *
 * Each team owns its own call file so nobody contends on `live/client.ts`.
 * `api` is the shared transport (base URL, bearer token, error mapping); these
 * wrappers only bind a path + DTO. Keep DTOs byte-faithful to the Go handlers —
 * `internal/commerce/transport/http/handler.go`,
 * `internal/live/transport/http/handler.go` and
 * `shared/contracts/openapi/v1.yaml`.
 */
import { api } from "../client";

// ---------------------------------------------------------------------------
// Commerce DTOs (internal/commerce/transport/http/handler.go)
// ---------------------------------------------------------------------------

export interface CommerceScopeDTO {
  tenantName: string;
  slug: string;
  preset: string;
  lifecycle: string;
  role: string;
}

export interface CommercePriceDTO {
  amountMinor: number;
  currency: string;
}

export interface CommerceProductDTO {
  id: string;
  offeringId: string;
  slug: string;
  title: string;
  description: string;
  status: string;
  price: CommercePriceDTO | null;
  createdAt: string;
  updatedAt: string;
}

/** Anonymous storefront: tenant identity plus active products only. */
export interface CommerceStorefrontDTO {
  tenant: { slug: string; name: string };
  products: CommerceProductDTO[];
}

export interface CommerceProductsDTO {
  scope: CommerceScopeDTO;
  products: CommerceProductDTO[];
}

export interface CommerceCartItemDTO {
  id: string;
  productId: string;
  offeringId: string;
  title: string;
  quantity: number;
  unitAmountMinor: number;
  lineAmountMinor: number;
  currency: string;
}

export interface CommerceCartDTO {
  /** Empty when the caller has no open cart row yet. */
  id: string;
  status: string;
  items: CommerceCartItemDTO[];
  subtotalMinor: number;
  currency: string;
  /** Opaque cart/price fingerprint; empty when checkout must be refused. */
  revision: string;
}

export interface CommerceCartViewDTO {
  scope: CommerceScopeDTO;
  cart: CommerceCartDTO;
}

export interface CommerceOrderItemDTO {
  id: string;
  productId: string;
  offeringId: string;
  title: string;
  quantity: number;
  unitAmountMinor: number;
  lineAmountMinor: number;
}

export interface CommercePaymentDTO {
  provider: string;
  intentId: string;
  status: string;
  amountMinor: number;
  currency: string;
}

export interface CommerceOrderDTO {
  id: string;
  userId: string;
  status: string;
  currency: string;
  totalMinor: number;
  items: CommerceOrderItemDTO[];
  payment: CommercePaymentDTO | null;
  refundQuote?: { paymentId: string; amountMinor: number; currency: string; simulated: boolean } | null;
  createdAt: string;
  updatedAt: string;
  paidAt: string | null;
  fulfilledAt: string | null;
  canceledAt: string | null;
}

export interface CommerceOrdersDTO {
  scope: CommerceScopeDTO;
  orders: CommerceOrderDTO[];
}

export interface CommerceCheckoutDTO {
  scope: CommerceScopeDTO;
  order: CommerceOrderDTO;
  payment: CommercePaymentDTO | null;
  redirectUrl?: string;
  reused?: boolean;
}

export interface CommerceRefundDTO {
  id: string;
  orderId: string;
  paymentId: string;
  orderItemId: string | null;
  status: string;
  amountMinor: number;
  currency: string;
  reason: string;
  providerRefundId: string;
  createdAt: string;
  completedAt: string | null;
}

export interface CommerceRefundEnvelopeDTO {
  scope: CommerceScopeDTO;
  refund: CommerceRefundDTO;
  simulated: boolean;
  orderStatus: string;
  remainingMinor: number;
}

export interface CommerceSettlementDTO {
  id: string;
  orderId: string;
  paymentId: string | null;
  refundId: string | null;
  kind: string;
  reference: string;
  amountMinor: number;
  currency: string;
  createdAt: string;
}

export interface CommerceSettlementSummaryDTO {
  currency: string;
  saleMinor: number;
  refundMinor: number;
  balanceMinor: number;
  settlementRows: number;
}

export interface CommerceSettlementsDTO {
  scope: CommerceScopeDTO;
  settlements: CommerceSettlementDTO[];
  summary: CommerceSettlementSummaryDTO;
}

/** Body of `PUT /commerce/products/{productId}` — the server replaces all fields. */
export interface CommerceProductInputDTO {
  offeringId: string;
  slug: string;
  title: string;
  description: string;
  status: string;
  priceMinor: number;
  currency: string;
}

export interface CommerceCheckoutInputDTO {
  idempotencyKey: string;
  cartRevision: string;
  provider: string;
}

// ---------------------------------------------------------------------------
// Live DTOs (internal/live/transport/http/handler.go)
// ---------------------------------------------------------------------------

export interface LiveSessionDTO {
  id: string;
  title: string;
  description: string;
  /** Server-derived: scheduled | live | closed | canceled. */
  state: string;
  startAt: string;
  endAt: string;
  timezone: string;
  capacity: number;
  joinedCount: number;
  recordingEnabled: boolean;
  hostUserId: string;
  branchId: string | null;
  offeringId: string | null;
  roomId?: string;
  startedAt: string | null;
  endedAt: string | null;
  canceledAt: string | null;
  cancelReason?: string;
}

export interface LiveConsentStateDTO {
  participation: boolean;
  recording: boolean;
  canGrantParticipation?: boolean;
  canRevokeParticipation?: boolean;
}

interface LiveConsentReceiptDTO {
  scope: CommerceScopeDTO;
  kind: "participation" | "recording";
  granted: boolean;
  noticeVersion: string;
  updatedAt: string;
}

export interface LiveParticipantDTO {
  userId: string;
  role: string;
  state: string;
  joinedAt: string | null;
  leftAt: string | null;
  lastSeenAt: string | null;
}

export interface LiveModerationDTO {
  id: string;
  actorId: string;
  targetUserId: string | null;
  action: string;
  reason: string;
  createdAt: string;
}

export interface LiveAttendanceEventDTO {
  kind: string;
  userId: string;
  occurredAt: string;
}

export interface LiveRecordingDTO {
  id: string;
  sessionId: string;
  assetId: string;
  /** processing | ready | failed */
  state: string;
  durationSeconds: number;
  createdAt: string;
}

export interface LiveSessionsDTO {
  scope: CommerceScopeDTO;
  sessions: LiveSessionDTO[];
  serverTime: string;
}

export interface LiveSessionDetailDTO {
  scope: CommerceScopeDTO;
  session: LiveSessionDTO;
  isHost: boolean;
  consent: LiveConsentStateDTO;
  recording: LiveRecordingDTO | null;
  participants: LiveParticipantDTO[];
  moderation: LiveModerationDTO[];
  attendance: LiveAttendanceEventDTO[];
  serverTime: string;
}

export interface LiveParticipantMinutesDTO {
  userId: string;
  minutes: number;
}

export interface LiveAttendanceSnapshotDTO {
  scope: CommerceScopeDTO;
  participants: LiveParticipantDTO[];
  events: LiveAttendanceEventDTO[];
  minutes: LiveParticipantMinutesDTO[];
  joinedCount: number;
}

// ---------------------------------------------------------------------------
// Calls
// ---------------------------------------------------------------------------

const tenantCommerce = (slug: string) => `/tenants/${encodeURIComponent(slug)}/commerce`;
const tenantLive = (slug: string) => `/tenants/${encodeURIComponent(slug)}/live`;

export const commerceApi = {
  /** Anonymous public catalog; never sends the bearer token. */
  storefront: (slug: string) =>
    api.get<CommerceStorefrontDTO>(`/storefronts/${encodeURIComponent(slug)}/products`, false),

  products: (slug: string, statuses?: string[]) => {
    const filter = statuses?.filter((status) => status.length > 0).join(",") ?? "";
    const query = filter ? `?status=${encodeURIComponent(filter)}` : "";
    return api.get<CommerceProductsDTO>(`${tenantCommerce(slug)}/products${query}`);
  },

  updateProduct: (slug: string, productId: string, input: CommerceProductInputDTO) =>
    api.put<{ scope: CommerceScopeDTO; product: CommerceProductDTO }>(
      `${tenantCommerce(slug)}/products/${encodeURIComponent(productId)}`,
      input,
    ),

  cart: (slug: string) => api.get<CommerceCartViewDTO>(`${tenantCommerce(slug)}/cart`),

  checkout: (slug: string, input: CommerceCheckoutInputDTO) =>
    api.post<CommerceCheckoutDTO>(`${tenantCommerce(slug)}/checkout`, input),

  checkoutStatus: (slug: string, orderId: string) =>
    api.get<CommerceCheckoutDTO>(`${tenantCommerce(slug)}/checkout/${encodeURIComponent(orderId)}`),

  orders: (slug: string, options?: { tenant?: boolean; limit?: number }) => {
    const params = new URLSearchParams();
    if (options?.tenant) params.set("scope", "tenant");
    if (options?.limit) params.set("limit", String(options.limit));
    const query = params.toString();
    return api.get<CommerceOrdersDTO>(`${tenantCommerce(slug)}/orders${query ? `?${query}` : ""}`);
  },

  refund: (slug: string, orderId: string, input: {
    orderItemId?: string; reason: string; amountMinor?: number; expectedPaymentId?: string;
  }) =>
    api.create<CommerceRefundEnvelopeDTO>(
      `${tenantCommerce(slug)}/orders/${encodeURIComponent(orderId)}/refunds`,
      input,
    ),

  settlements: (slug: string, options?: { limit?: number }) => {
    const query = options?.limit ? `?limit=${options.limit}` : "";
    return api.get<CommerceSettlementsDTO>(`${tenantCommerce(slug)}/settlements${query}`);
  },

  liveSessions: (slug: string, branchId?: string) => {
    const query = branchId ? `?branchId=${encodeURIComponent(branchId)}` : "";
    return api.get<LiveSessionsDTO>(`${tenantLive(slug)}/sessions${query}`);
  },

  liveSession: (slug: string, sessionId: string) =>
    api.get<LiveSessionDetailDTO>(`${tenantLive(slug)}/sessions/${encodeURIComponent(sessionId)}`),

  liveParticipationConsent: (slug: string, sessionId: string, granted: boolean) =>
    api.post<LiveConsentReceiptDTO>(`${tenantLive(slug)}/sessions/${encodeURIComponent(sessionId)}/consent`, {
      kind: "participation", granted,
    }),

  liveAttendance: (slug: string, sessionId: string) =>
    api.get<LiveAttendanceSnapshotDTO>(
      `${tenantLive(slug)}/sessions/${encodeURIComponent(sessionId)}/attendance`,
    ),
};
