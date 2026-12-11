DO $$
BEGIN
    IF (SELECT count(*) FROM course_offerings WHERE course_version_id IS NULL) <> 2
       OR (SELECT count(*) FROM course_offerings) <> 2 THEN
        RAISE EXCEPTION 'step 19 offerings must survive without an invented historical pin';
    END IF;

    IF (SELECT array_agg(right(id::text, 1)::int ORDER BY attempt_id, position) FROM attempt_answers)
           IS DISTINCT FROM ARRAY[2, 3, 1, 4]
       OR (SELECT array_agg(position ORDER BY attempt_id, position) FROM attempt_answers)
           IS DISTINCT FROM ARRAY[0, 1, 2, 0] THEN
        RAISE EXCEPTION 'attempt answers did not retain the old (created_at, id) order';
    END IF;

    IF EXISTS (SELECT FROM orders WHERE checkout_cart_revision IS NOT NULL) THEN
        RAISE EXCEPTION 'the migration assigned a cart revision to a historical order';
    END IF;
END $$;
