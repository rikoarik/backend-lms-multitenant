# Agent B — WP08 Live (FR-16)

Baca `docs/backend/prompts/common.md` dan patuhi semua aturan di sana.

## Dependensi

WP03 (media), WP04 (learning/offering), WP06 (calendar) sudah selesai dan
terverifikasi.

## Migrasi

`db/migrations/000013_live.sql` (reservasi; jangan pakai nomor lain).

## Tabel

`live_sessions`, `live_join_tokens`, `live_participants`, `live_consents`,
`live_attendance_events`, `live_recordings`, `live_replay_tokens`,
`live_moderation_actions`.

Wajib: RLS tenant, grant `dexotic_app`, index FK, unique constraint untuk
attendance dedupe dan token single-use bila dipakai.

## Domain

- Window sesi: `scheduled|live|closed|canceled` dihitung server-side dari waktu
  dan aksi host; jangan percaya state dari client.
- Kapasitas peserta ditegakkan di server.
- Join token scoped ke session + role + TTL; single-use bila desain memilih itu.
- Consent wajib sebelum join dan sebelum recording.
- Attendance heartbeat dedupe (satu peserta tidak dihitung berkali-kali).
- Moderasi hanya host/teacher/admin berwenang; aksi append-only dengan alasan.
- Replay token scoped dan punya expiry.

## Ports

- `RTCProvider` (`CreateRoom`, `IssueJoinToken`, `EndRoom`) + stub lokal.
- `RecordingSink` untuk attach recording ke media WP03; live tidak menyimpan byte.
- Provider nyata fail closed sampai G1.

## Endpoint minimal

- Create/schedule session, list/detail.
- Join token, consent.
- Start/end session.
- Attendance.
- Recording publish.
- Replay.
- Moderation action.

Ikuti envelope `/tenants/{tenantSlug}/...`. Jangan wire ke `main.go`.

## Larangan

- Jangan hardcode provider/room config.
- Jangan mengumpulkan kamera/mikrofon di luar consent.
- Jangan menulis tabel WP03/WP04 langsung.

## Test wajib

- Unit: state derivation, kapasitas, TTL/scope token, consent gate, moderasi.
- Transport: httptest untuk join/consent/start/end/moderation.
- Integration+race: RLS isolation, cross-tenant session ditolak, attendance dedupe.
- E2E `wp08-e2e.sh`: schedule → join token → consent → start → attendance →
  end → recording attach → replay; plus cross-tenant denial.

## Blocked

Vendor SFU/RTC, recording storage, CDN playback (G1). Tulis eksplisit.
