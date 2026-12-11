BEGIN;

DO $$
DECLARE
    violated_constraint text;
    failure_message text;
BEGIN
    BEGIN
        INSERT INTO course_offerings (id, tenant_id, course_id, mode)
        VALUES (gen_random_uuid(), '10000000-0000-0000-0000-000000000001',
                '30000000-0000-0000-0000-000000000001', 'self_paced');
        RAISE EXCEPTION 'a new offering was accepted without a version pin';
    EXCEPTION WHEN raise_exception THEN
        GET STACKED DIAGNOSTICS failure_message = MESSAGE_TEXT;
        IF failure_message <> 'new offering requires a course version' THEN
            RAISE;
        END IF;
    END;

    BEGIN
        UPDATE course_offerings SET course_version_id = '40000000-0000-0000-0000-000000000002'
        WHERE id = '50000000-0000-0000-0000-000000000001';
        RAISE EXCEPTION 'an offering was allowed to pin a foreign tenant version';
    EXCEPTION WHEN foreign_key_violation THEN
        GET STACKED DIAGNOSTICS violated_constraint = CONSTRAINT_NAME;
        IF violated_constraint <> 'course_offerings_version_scope_fk' THEN
            RAISE;
        END IF;
    END;

    UPDATE course_offerings SET course_version_id = '40000000-0000-0000-0000-000000000001'
    WHERE id = '50000000-0000-0000-0000-000000000001';
    BEGIN
        UPDATE course_offerings SET course_version_id = NULL
        WHERE id = '50000000-0000-0000-0000-000000000001';
        RAISE EXCEPTION 'an existing offering pin was allowed to change';
    EXCEPTION WHEN raise_exception THEN
        GET STACKED DIAGNOSTICS failure_message = MESSAGE_TEXT;
        IF failure_message <> 'offering version pin is immutable' THEN
            RAISE;
        END IF;
    END;

    BEGIN
        UPDATE attempt_answers SET position = 7
        WHERE id = '90000000-0000-0000-0000-000000000001';
        RAISE EXCEPTION 'an existing answer position was allowed to change';
    EXCEPTION WHEN raise_exception THEN
        GET STACKED DIAGNOSTICS failure_message = MESSAGE_TEXT;
        IF failure_message <> 'attempt answer position is immutable' THEN
            RAISE;
        END IF;
    END;
END $$;

ROLLBACK;
