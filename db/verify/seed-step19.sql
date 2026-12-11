BEGIN;

INSERT INTO tenants (id, slug, name) VALUES
    ('10000000-0000-0000-0000-000000000001', 'be00-fixture-a', 'BE00 Fixture A'),
    ('10000000-0000-0000-0000-000000000002', 'be00-fixture-b', 'BE00 Fixture B');
INSERT INTO users (id, email, email_verified) VALUES
    ('20000000-0000-0000-0000-000000000001', 'a@be00.example.invalid', true),
    ('20000000-0000-0000-0000-000000000002', 'b@be00.example.invalid', true);
INSERT INTO memberships (tenant_id, user_id) VALUES
    ('10000000-0000-0000-0000-000000000001', '20000000-0000-0000-0000-000000000001'),
    ('10000000-0000-0000-0000-000000000002', '20000000-0000-0000-0000-000000000002');

INSERT INTO courses (id, tenant_id, title, status) VALUES
    ('30000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001', 'A private', 'published'),
    ('30000000-0000-0000-0000-000000000002', '10000000-0000-0000-0000-000000000002', 'B private', 'published');
INSERT INTO course_versions (id, tenant_id, course_id, version, content) VALUES
    ('40000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001',
     '30000000-0000-0000-0000-000000000001', 1, '{}'),
    ('40000000-0000-0000-0000-000000000002', '10000000-0000-0000-0000-000000000002',
     '30000000-0000-0000-0000-000000000002', 1, '{}');

-- Step 19 has no offering pin, even when a course already has a published version.
INSERT INTO course_offerings (id, tenant_id, course_id, mode, status) VALUES
    ('50000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001',
     '30000000-0000-0000-0000-000000000001', 'self_paced', 'active'),
    ('50000000-0000-0000-0000-000000000002', '10000000-0000-0000-0000-000000000002',
     '30000000-0000-0000-0000-000000000002', 'self_paced', 'active');
INSERT INTO assessments (id, tenant_id, course_id, title, total_points) VALUES
    ('60000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001',
     '30000000-0000-0000-0000-000000000001', 'A quiz', 3),
    ('60000000-0000-0000-0000-000000000002', '10000000-0000-0000-0000-000000000002',
     '30000000-0000-0000-0000-000000000002', 'B quiz', 2);
INSERT INTO assessment_attempts
    (id, tenant_id, assessment_id, offering_id, learner_user_id, attempt_number, state,
     started_at, released_at, total_score)
VALUES
    ('70000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001',
     '60000000-0000-0000-0000-000000000001', '50000000-0000-0000-0000-000000000001',
     '20000000-0000-0000-0000-000000000001', 1, 'released', '2026-01-01 09:00:00+00', '2026-01-01 10:00:00+00', 3),
    ('70000000-0000-0000-0000-000000000002', '10000000-0000-0000-0000-000000000002',
     '60000000-0000-0000-0000-000000000002', '50000000-0000-0000-0000-000000000002',
     '20000000-0000-0000-0000-000000000002', 1, 'released', '2026-01-01 09:00:00+00', '2026-01-01 10:00:00+00', 1);
INSERT INTO grade_publications (id, tenant_id, assessment_id, learner_user_id, reason)
SELECT gen_random_uuid(), tenant_id, assessment_id, learner_user_id, 'BE00 fixture' FROM assessment_attempts;
INSERT INTO question_bank_questions (id, tenant_id, kind, prompt)
SELECT ('80000000-0000-0000-0000-00000000000' || n)::uuid,
       CASE WHEN n = 4 THEN '10000000-0000-0000-0000-000000000002'::uuid
            ELSE '10000000-0000-0000-0000-000000000001'::uuid END,
       'short_answer', 'Fixture question ' || n
FROM generate_series(1, 4) AS n;

-- Insert out of order, with a timestamp tie and a second attempt that must restart at zero.
INSERT INTO attempt_answers (id, tenant_id, attempt_id, question_id, prompt_snapshot, kind_snapshot,
                             answer, awarded_points, created_at)
SELECT ('90000000-0000-0000-0000-00000000000' || n)::uuid,
       ('10000000-0000-0000-0000-00000000000' || tenant_no)::uuid,
       ('70000000-0000-0000-0000-00000000000' || tenant_no)::uuid,
       ('80000000-0000-0000-0000-00000000000' || n)::uuid,
       'Fixture question ' || n, 'short_answer', jsonb_build_array('answer-' || n), 1,
       '2026-01-01 09:01:00+00'::timestamptz + minute_offset * interval '1 minute'
FROM (VALUES (3, 1, 0), (1, 1, 1), (2, 1, 0), (4, 2, 0)) AS answers(n, tenant_no, minute_offset);

INSERT INTO orders (id, tenant_id, user_id, status, currency, total_minor, idempotency_key) VALUES
    ('a0000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001',
     '20000000-0000-0000-0000-000000000001', 'paid', 'IDR', 125000, 'be00-order-a'),
    ('a0000000-0000-0000-0000-000000000002', '10000000-0000-0000-0000-000000000002',
     '20000000-0000-0000-0000-000000000002', 'paid', 'IDR', 240000, 'be00-order-b');
INSERT INTO payments (id, tenant_id, order_id, provider, intent_id, status, amount_minor, currency) VALUES
    ('b0000000-0000-0000-0000-000000000001', '10000000-0000-0000-0000-000000000001',
     'a0000000-0000-0000-0000-000000000001', 'be00-fixture', 'be00-payment-a', 'succeeded', 125000, 'IDR'),
    ('b0000000-0000-0000-0000-000000000002', '10000000-0000-0000-0000-000000000002',
     'a0000000-0000-0000-0000-000000000002', 'be00-fixture', 'be00-payment-b', 'succeeded', 240000, 'IDR');

COMMIT;
