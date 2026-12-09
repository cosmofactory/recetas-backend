-- +goose Up
-- The credit of a free photo (CNT-6, D-CNT6-3), one per dish or variation
-- (it covers every photo role); NULL for a generated photo or none. Stored as
-- the bundle's credit object, read and written whole: it is never queried by
-- field. The check keeps it an object with the fields every reader needs.
-- Additive, so the running release ignores it.
ALTER TABLE dishes ADD COLUMN photo_credit JSONB CONSTRAINT dishes_photo_credit_check
    CHECK (jsonb_typeof(photo_credit) = 'object'
        AND photo_credit ?& ARRAY['author', 'license', 'licenseUrl', 'sourceUrl', 'cropped']);
ALTER TABLE variations ADD COLUMN photo_credit JSONB CONSTRAINT variations_photo_credit_check
    CHECK (jsonb_typeof(photo_credit) = 'object'
        AND photo_credit ?& ARRAY['author', 'license', 'licenseUrl', 'sourceUrl', 'cropped']);

-- +goose Down
-- Drops the stored credits; a re-import of the last bundle after rolling
-- forward restores them.
ALTER TABLE variations DROP COLUMN photo_credit;
ALTER TABLE dishes DROP COLUMN photo_credit;
