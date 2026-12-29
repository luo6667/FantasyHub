ALTER TABLE kb_documents
    DROP CONSTRAINT kb_documents_source_type_check,
    ADD CONSTRAINT kb_documents_source_type_check
    CHECK (source_type IN ('markdown','pdf','rss','web'));
