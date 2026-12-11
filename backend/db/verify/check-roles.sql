DO $$
BEGIN
    IF NOT EXISTS (
        SELECT FROM pg_roles WHERE rolname = 'dexotic_app'
        AND NOT (rolsuper OR rolbypassrls OR rolcanlogin OR rolinherit OR rolcreaterole OR rolcreatedb OR rolreplication)
    ) THEN
        RAISE EXCEPTION 'dexotic_app is missing or has unsafe role attributes';
    END IF;

    IF EXISTS (SELECT FROM pg_auth_members WHERE member = 'dexotic_app'::regrole)
       OR EXISTS (
           SELECT FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
           WHERE n.nspname IN ('public', 'dexotic_be00') AND c.relowner = 'dexotic_app'::regrole
       ) THEN
        RAISE EXCEPTION 'dexotic_app has role membership or owns application relations';
    END IF;

    IF has_schema_privilege('dexotic_app', 'public', 'CREATE')
       OR has_schema_privilege('dexotic_app', 'dexotic_be00', 'USAGE,CREATE')
       OR has_table_privilege('dexotic_app', 'dexotic_be00.goose_db_version', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
       OR has_table_privilege('dexotic_app', 'dexotic_be00.migration_hashes', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE') THEN
        RAISE EXCEPTION 'dexotic_app can create public objects or access migration metadata';
    END IF;
END $$;
