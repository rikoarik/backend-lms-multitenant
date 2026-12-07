# Cross-module ports — provisional contract (WP07–WP11)

Bentuk interface di bawah adalah kesepakatan koordinasi, bukan kode final. Setiap
consumer mendefinisikan interface kecil di boundary-nya sendiri; lead menulis
adapter di `apps/api/main.go`. Port yang bergantung provider wajib punya stub
deterministik dan fail closed di runtime.

## WP07 Commerce → WP04 Learning

```go
type EnrollmentGrantor interface {
    GrantPaidAccess(ctx context.Context, tenantID, offeringID, learnerID, orderID uuid.UUID) error
    RevokePaidAccess(ctx context.Context, tenantID, offeringID, learnerID, orderID uuid.UUID, reason string) error
}
```

- Commerce tidak pernah menulis `course_enrollments`.
- Lead adapter memanggil application service learning.

## PaymentProvider (WP07)

```go
type PaymentProvider interface {
    CreateIntent(ctx context.Context, in IntentInput) (Intent, error)
    VerifyWebhook(ctx context.Context, headers map[string]string, body []byte) (WebhookEvent, error)
    Refund(ctx context.Context, in RefundInput) (RefundResult, error)
}
```

- Stub simulator untuk test; provider nyata ditunda ke G1.
- Signature verification adalah tanggung jawab adapter provider, bukan handler.

## WP08 Live

```go
type RTCProvider interface {
    CreateRoom(ctx context.Context, in RoomInput) (Room, error)
    IssueJoinToken(ctx context.Context, in JoinInput) (JoinToken, error)
    EndRoom(ctx context.Context, roomID string) error
}

type RecordingSink interface {
    AttachRecording(ctx context.Context, tenantID, sessionID, assetID uuid.UUID) error
}
```

- Byte recording ditangani WP03 media; live hanya menyimpan referensi asset.

## WP09 AI

```go
type ModelProvider interface {
    Complete(ctx context.Context, in ModelRequest) (ModelResponse, error)
}

type ContentRetriever interface {
    AuthorizedChunks(ctx context.Context, actorID, tenantID, courseID uuid.UUID, query string, limit int) ([]Chunk, error)
}

type DraftSink interface {
    SaveCourseDraft(ctx context.Context, tenantID, actorID uuid.UUID, draft CourseDraftInput) (uuid.UUID, error)
    SaveQuestionDraft(ctx context.Context, tenantID, actorID uuid.UUID, draft QuestionDraftInput) (uuid.UUID, error)
}
```

- AI tidak pernah publish, menilai, menagih, atau memberi permission.
- Retrieval wajib difilter tenant + course + enrollment.

## WP10/11 Sectors

```go
type LiveSessionPort interface {
    Schedule(ctx context.Context, tenantID uuid.UUID, in SessionInput) (SessionRef, error)
    JoinToken(ctx context.Context, tenantID, sessionID, userID uuid.UUID) (JoinToken, error)
}

type InvoicePort interface {
    CreateInvoice(ctx context.Context, tenantID uuid.UUID, in InvoiceInput) (InvoiceRef, error)
}
```

- Sampai adapter WP08/WP07 ada, endpoint sektor yang membutuhkan port ini wajib
  fail closed dengan `CodeUnavailable`, bukan mock.
