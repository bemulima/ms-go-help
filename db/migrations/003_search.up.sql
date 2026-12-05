CREATE INDEX help_article_translation_search_idx ON help_article_translation USING gin (to_tsvector('simple'::regconfig,title||' '||summary||' '||content));
CREATE INDEX help_topic_translation_search_idx ON help_topic_translation USING gin (to_tsvector('simple'::regconfig,title||' '||description));
CREATE INDEX help_topic_revision_category_idx ON help_topic_revision(category_id);
CREATE INDEX help_article_topic_idx ON help_article(topic_id);
