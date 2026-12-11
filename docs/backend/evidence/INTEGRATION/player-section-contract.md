# Learning player section contract checkpoint

The provisional OpenAPI player response and Go handler serialize `section` as a string. The handwritten live web DTO previously declared an object or null; it now matches the current server and contract. No API schema or runtime endpoint changed.

Verification: `npm --workspace @lms/web run typecheck` and `npm --workspace @lms/web run test -- lib/api/live/modules/learner.test.ts` passed; `npm run baseline:check` confirmed the eight protected baseline specifications are unchanged. This check does not validate a running server or replace generated OpenAPI clients. Generation and migration away from handwritten DTOs remain outstanding.
