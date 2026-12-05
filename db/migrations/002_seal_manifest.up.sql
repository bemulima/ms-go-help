CREATE FUNCTION help_sealed_manifest() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE active_version bigint;
DECLARE target_version bigint;
BEGIN
    SELECT COALESCE(r.version,0) INTO active_version FROM help_catalog_state s
    LEFT JOIN help_catalog_release r ON r.id=s.active_release_id WHERE s.id FOR UPDATE OF s;
    SELECT version INTO target_version FROM help_catalog_release WHERE id=NEW.release_id;
    IF target_version <= active_version THEN
        RAISE EXCEPTION 'published help manifest is sealed' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER sealed_manifest BEFORE INSERT ON help_release_category FOR EACH ROW EXECUTE FUNCTION help_sealed_manifest();
CREATE TRIGGER sealed_manifest BEFORE INSERT ON help_release_topic FOR EACH ROW EXECUTE FUNCTION help_sealed_manifest();
CREATE TRIGGER sealed_manifest BEFORE INSERT ON help_release_article FOR EACH ROW EXECUTE FUNCTION help_sealed_manifest();
