DO $migration$
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('fantasy-hub:bookmark-categories'));
    IF to_regclass('bookmark_tags') IS NULL THEN
        CREATE TABLE bookmark_tags (
            id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
            name TEXT NOT NULL UNIQUE
        );
        INSERT INTO bookmark_tags (name)
            SELECT DISTINCT btrim(tag.value)
            FROM bookmarks AS bookmark
            CROSS JOIN LATERAL jsonb_array_elements_text(bookmark.tags) AS tag(value)
            WHERE btrim(tag.value) <> '';
    END IF;
    IF to_regclass('bookmark_categories') IS NULL THEN
        CREATE TABLE bookmark_categories (
            id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
            purpose TEXT NOT NULL UNIQUE,
            name TEXT NOT NULL,
            icon TEXT NOT NULL,
            position INTEGER NOT NULL
        );

        INSERT INTO bookmark_categories (purpose, name, icon, position) VALUES
            ('learn', '想学', 'book', 0),
            ('use', '想用', 'rocket', 1),
            ('reference', '参考', 'bookmark', 2),
            ('interview', '面试', 'briefcase', 3),
            ('inspire', '灵感', 'lightbulb', 4),
            ('tool', '工具', 'wrench', 5);
        ALTER TABLE bookmarks
            DROP CONSTRAINT IF EXISTS bookmarks_purpose_check,
            ALTER COLUMN purpose DROP DEFAULT,
            ALTER COLUMN purpose TYPE TEXT,
            ADD CONSTRAINT bookmarks_purpose_fkey FOREIGN KEY (purpose) REFERENCES bookmark_categories (purpose);
        DROP TABLE IF EXISTS bookmark_daily_digests;
    END IF;
    IF EXISTS (
        SELECT 1 FROM pg_attribute
        WHERE attrelid = to_regclass('bookmarks') AND attname = 'summary' AND NOT attisdropped
    ) THEN
        ALTER TABLE bookmarks DROP COLUMN summary;
    END IF;
END;
$migration$;
