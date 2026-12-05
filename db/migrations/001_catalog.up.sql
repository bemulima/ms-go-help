CREATE TABLE help_category (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE CHECK (code ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$' AND length(code)<=160),
    draft_revision_id uuid,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE help_category_revision (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    category_id uuid NOT NULL REFERENCES help_category(id),
    parent_id uuid REFERENCES help_category(id),
    version bigint NOT NULL CHECK (version>0),
    status text NOT NULL CHECK (status IN ('ACTIVE','ARCHIVED')),
    sort_order integer NOT NULL DEFAULT 0,
    created_by uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (parent_id IS DISTINCT FROM category_id),
    UNIQUE (category_id,version), UNIQUE(category_id,id)
);
ALTER TABLE help_category ADD FOREIGN KEY (id,draft_revision_id) REFERENCES help_category_revision(category_id,id);
CREATE TABLE help_category_translation (
    revision_id uuid NOT NULL REFERENCES help_category_revision(id),
    locale text NOT NULL CHECK (locale IN ('ru','en','kk','ky','uz','tg','tk')),
    title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 256),
    description text NOT NULL DEFAULT '' CHECK (length(description)<=4096),
    PRIMARY KEY (revision_id,locale)
);
CREATE TABLE help_topic (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE CHECK (code ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$' AND length(code)<=160),
    draft_revision_id uuid,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE help_topic_revision (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    topic_id uuid NOT NULL REFERENCES help_topic(id),
    category_id uuid NOT NULL REFERENCES help_category(id),
    version bigint NOT NULL CHECK (version>0),
    visibility text NOT NULL CHECK (visibility IN ('PUBLIC','AUTHENTICATED','RESTRICTED')),
    status text NOT NULL CHECK (status IN ('ACTIVE','ARCHIVED')),
    sort_order integer NOT NULL DEFAULT 0,
    created_by uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(topic_id,version), UNIQUE(topic_id,id)
);
ALTER TABLE help_topic ADD FOREIGN KEY (id,draft_revision_id) REFERENCES help_topic_revision(topic_id,id);
CREATE TABLE help_topic_translation (
    revision_id uuid NOT NULL REFERENCES help_topic_revision(id),
    locale text NOT NULL CHECK (locale IN ('ru','en','kk','ky','uz','tg','tk')),
    title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 256),
    description text NOT NULL DEFAULT '' CHECK (length(description)<=4096),
    PRIMARY KEY (revision_id,locale)
);
CREATE TABLE help_topic_alias (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    topic_revision_id uuid NOT NULL REFERENCES help_topic_revision(id),
    locale text NOT NULL CHECK (locale IN ('ru','en','kk','ky','uz','tg','tk')),
    alias text NOT NULL CHECK (length(btrim(alias)) BETWEEN 1 AND 256),
    normalized_alias text NOT NULL CHECK (length(btrim(normalized_alias)) BETWEEN 1 AND 256),
    UNIQUE(topic_revision_id,locale,normalized_alias)
);
CREATE TABLE help_topic_intent (
    topic_revision_id uuid NOT NULL REFERENCES help_topic_revision(id),
    intent_code text NOT NULL CHECK (intent_code IN ('help.identity','help.capabilities','help.limitations','help.learning_process','help.platform','help.feature_usage','help.availability')),
    PRIMARY KEY(topic_revision_id,intent_code)
);
CREATE TABLE help_topic_relation (
    topic_revision_id uuid NOT NULL REFERENCES help_topic_revision(id),
    related_topic_id uuid NOT NULL REFERENCES help_topic(id),
    relation_type text NOT NULL CHECK (relation_type IN ('RELATED','PREREQUISITE','NEXT')),
    sort_order integer NOT NULL DEFAULT 0,
    PRIMARY KEY(topic_revision_id,related_topic_id,relation_type)
);
CREATE TABLE help_topic_capability (
    topic_revision_id uuid NOT NULL REFERENCES help_topic_revision(id),
    actor_type text NOT NULL CHECK (length(actor_type) BETWEEN 1 AND 64),
    capability_code text NOT NULL CHECK (length(capability_code) BETWEEN 1 AND 160),
    required boolean NOT NULL DEFAULT true,
    PRIMARY KEY(topic_revision_id,actor_type,capability_code)
);
CREATE TABLE help_article (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    topic_id uuid NOT NULL REFERENCES help_topic(id),
    variant_code text NOT NULL CHECK (variant_code ~ '^[a-z][a-z0-9_]*$' AND length(variant_code)<=64),
    draft_revision_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(topic_id,variant_code)
);
CREATE TABLE help_article_revision (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    article_id uuid NOT NULL REFERENCES help_article(id),
    version bigint NOT NULL CHECK (version>0),
    actor_type text NOT NULL DEFAULT '' CHECK (length(actor_type)<=64),
    visibility text NOT NULL CHECK (visibility IN ('PUBLIC','AUTHENTICATED','RESTRICTED')),
    audience_roles text[] NOT NULL DEFAULT '{}',
    status text NOT NULL CHECK (status IN ('ACTIVE','ARCHIVED')),
    priority integer NOT NULL DEFAULT 0,
    created_by uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (visibility <> 'PUBLIC' OR cardinality(audience_roles)=0),
    CHECK (visibility <> 'RESTRICTED' OR cardinality(audience_roles)>0),
    UNIQUE(article_id,version), UNIQUE(article_id,id)
);
ALTER TABLE help_article ADD FOREIGN KEY (id,draft_revision_id) REFERENCES help_article_revision(article_id,id);
CREATE TABLE help_article_translation (
    revision_id uuid NOT NULL REFERENCES help_article_revision(id),
    locale text NOT NULL CHECK (locale IN ('ru','en','kk','ky','uz','tg','tk')),
    title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 256),
    summary text NOT NULL DEFAULT '' CHECK (length(summary)<=4096),
    content text NOT NULL CHECK (length(btrim(content)) BETWEEN 1 AND 16000),
    content_format text NOT NULL DEFAULT 'plain' CHECK (content_format IN ('plain','markdown')),
    steps jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(steps)='array' AND octet_length(steps::text)<=8192),
    links jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(links)='array' AND octet_length(links::text)<=4096),
    PRIMARY KEY(revision_id,locale)
);
CREATE TABLE help_article_condition (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    revision_id uuid NOT NULL REFERENCES help_article_revision(id),
    condition_type text NOT NULL CHECK (condition_type IN ('ROLE','ACTOR_TYPE','FEATURE_FLAG','PERMISSION','SUBSCRIPTION','CONTEXT','CAPABILITY')),
    condition_value jsonb NOT NULL CHECK (jsonb_typeof(condition_value)='string' AND octet_length(condition_value::text)<=256),
    UNIQUE(revision_id,condition_type,condition_value)
);
CREATE TABLE help_catalog_release (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    version bigint NOT NULL UNIQUE CHECK(version>0),
    previous_release_id uuid REFERENCES help_catalog_release(id),
    published_by uuid NOT NULL,
    published_at timestamptz NOT NULL DEFAULT now(),
    checksum text NOT NULL CHECK(checksum ~ '^[0-9a-f]{64}$')
);
CREATE TABLE help_release_category (
    release_id uuid NOT NULL REFERENCES help_catalog_release(id),
    category_id uuid NOT NULL,
    revision_id uuid NOT NULL,
    PRIMARY KEY(release_id,category_id),
    FOREIGN KEY(category_id,revision_id) REFERENCES help_category_revision(category_id,id)
);
CREATE TABLE help_release_topic (
    release_id uuid NOT NULL REFERENCES help_catalog_release(id),
    topic_id uuid NOT NULL,
    revision_id uuid NOT NULL,
    PRIMARY KEY(release_id,topic_id),
    FOREIGN KEY(topic_id,revision_id) REFERENCES help_topic_revision(topic_id,id)
);
CREATE TABLE help_release_article (
    release_id uuid NOT NULL REFERENCES help_catalog_release(id),
    article_id uuid NOT NULL,
    revision_id uuid NOT NULL,
    PRIMARY KEY(release_id,article_id),
    FOREIGN KEY(article_id,revision_id) REFERENCES help_article_revision(article_id,id)
);
CREATE TABLE help_catalog_state (
    id boolean PRIMARY KEY DEFAULT true CHECK(id),
    active_release_id uuid REFERENCES help_catalog_release(id),
    draft_version bigint NOT NULL DEFAULT 0 CHECK(draft_version>=0),
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO help_catalog_state(id) VALUES(true);
CREATE TABLE help_audit_log (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    principal_id uuid NOT NULL,
    operation text NOT NULL,
    entity_id uuid,
    revision_id uuid,
    request_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE help_usage_daily (
    date date NOT NULL,
    topic_code text NOT NULL DEFAULT '',
    intent_code text NOT NULL DEFAULT '',
    locale text NOT NULL,
    channel text NOT NULL,
    outcome text NOT NULL,
    count bigint NOT NULL DEFAULT 0 CHECK(count>=0),
    PRIMARY KEY(date,topic_code,intent_code,locale,channel,outcome)
);
CREATE TABLE help_command_receipt (
    principal_id uuid NOT NULL,
    operation text NOT NULL,
    idempotency_key text NOT NULL CHECK(length(idempotency_key) BETWEEN 1 AND 128),
    request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
    result_ref jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    PRIMARY KEY(principal_id,operation,idempotency_key)
);
CREATE INDEX help_alias_lookup ON help_topic_alias(locale,normalized_alias);
CREATE INDEX help_release_category_revision_idx ON help_release_category(revision_id);
CREATE INDEX help_release_topic_revision_idx ON help_release_topic(revision_id);
CREATE INDEX help_release_article_revision_idx ON help_release_article(revision_id);

-- Published manifests and revision bodies are append-only. Revisions must be
-- assembled within the same owner transaction before publication. Stable IDs
-- cannot be moved to another topic or given another code.
CREATE FUNCTION help_no_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'immutable help record' USING ERRCODE='23514';
END $$;
CREATE FUNCTION help_stable_identity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF (to_jsonb(NEW)-'draft_revision_id') <> (to_jsonb(OLD)-'draft_revision_id') THEN
        RAISE EXCEPTION 'immutable help identity' USING ERRCODE='23514';
    END IF;
    RETURN NEW;
END $$;
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['help_category_revision','help_topic_revision','help_article_revision','help_category_translation','help_topic_translation','help_topic_alias','help_topic_intent','help_topic_relation','help_topic_capability','help_article_translation','help_article_condition','help_catalog_release','help_release_category','help_release_topic','help_release_article','help_audit_log']
    LOOP
        EXECUTE format('CREATE TRIGGER immutable_record BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION help_no_change()', t);
    END LOOP;
    FOREACH t IN ARRAY ARRAY['help_category','help_topic','help_article']
    LOOP
        EXECUTE format('CREATE TRIGGER immutable_identity BEFORE UPDATE ON %I FOR EACH ROW EXECUTE FUNCTION help_stable_identity()',t);
        EXECUTE format('CREATE TRIGGER immutable_delete BEFORE DELETE ON %I FOR EACH ROW EXECUTE FUNCTION help_no_change()',t);
    END LOOP;
END $$;
CREATE FUNCTION help_sealed_revision() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE rev uuid;
DECLARE sealed boolean;
BEGIN
    -- Serializes attachment insertion with publication by the owner.
    PERFORM 1 FROM help_catalog_state WHERE id FOR UPDATE;
    rev := (to_jsonb(NEW)->>TG_ARGV[0])::uuid;
    EXECUTE format('SELECT EXISTS(SELECT 1 FROM %I WHERE revision_id=$1)',TG_ARGV[1]) INTO sealed USING rev;
    IF sealed THEN RAISE EXCEPTION 'published help revision is sealed' USING ERRCODE='23514'; END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER sealed_insert BEFORE INSERT ON help_category_translation FOR EACH ROW EXECUTE FUNCTION help_sealed_revision('revision_id','help_release_category');
CREATE TRIGGER sealed_insert BEFORE INSERT ON help_topic_translation FOR EACH ROW EXECUTE FUNCTION help_sealed_revision('revision_id','help_release_topic');
CREATE TRIGGER sealed_insert BEFORE INSERT ON help_topic_alias FOR EACH ROW EXECUTE FUNCTION help_sealed_revision('topic_revision_id','help_release_topic');
CREATE TRIGGER sealed_insert BEFORE INSERT ON help_topic_intent FOR EACH ROW EXECUTE FUNCTION help_sealed_revision('topic_revision_id','help_release_topic');
CREATE TRIGGER sealed_insert BEFORE INSERT ON help_topic_relation FOR EACH ROW EXECUTE FUNCTION help_sealed_revision('topic_revision_id','help_release_topic');
CREATE TRIGGER sealed_insert BEFORE INSERT ON help_topic_capability FOR EACH ROW EXECUTE FUNCTION help_sealed_revision('topic_revision_id','help_release_topic');
CREATE TRIGGER sealed_insert BEFORE INSERT ON help_article_translation FOR EACH ROW EXECUTE FUNCTION help_sealed_revision('revision_id','help_release_article');
CREATE TRIGGER sealed_insert BEFORE INSERT ON help_article_condition FOR EACH ROW EXECUTE FUNCTION help_sealed_revision('revision_id','help_release_article');
