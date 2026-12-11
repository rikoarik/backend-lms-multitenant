-- Compare all original fixture fields; exclude only columns added after step 19.
SELECT jsonb_build_object(
    'tenants', (SELECT jsonb_agg(t ORDER BY id) FROM tenants t),
    'users', (SELECT jsonb_agg(t ORDER BY id) FROM users t),
    'memberships', (SELECT jsonb_agg(t ORDER BY id) FROM memberships t),
    'courses', (SELECT jsonb_agg(t ORDER BY id) FROM courses t),
    'course_versions', (SELECT jsonb_agg(t ORDER BY id) FROM course_versions t),
    'course_offerings', (SELECT jsonb_agg(to_jsonb(t) - 'course_version_id' ORDER BY id) FROM course_offerings t),
    'assessments', (SELECT jsonb_agg(t ORDER BY id) FROM assessments t),
    'assessment_attempts', (SELECT jsonb_agg(t ORDER BY id) FROM assessment_attempts t),
    'grade_publications', (SELECT jsonb_agg(t ORDER BY id) FROM grade_publications t),
    'attempt_answers', (SELECT jsonb_agg(to_jsonb(t) - 'position' ORDER BY id) FROM attempt_answers t),
    'orders', (SELECT jsonb_agg(to_jsonb(t) - 'checkout_cart_revision' ORDER BY id) FROM orders t),
    'payments', (SELECT jsonb_agg(t ORDER BY id) FROM payments t)
);
