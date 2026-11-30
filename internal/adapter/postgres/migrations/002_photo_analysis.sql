-- +goose Up
ALTER TABLE photo
    ADD COLUMN analysis_status   TEXT NOT NULL DEFAULT 'pending',
    ADD COLUMN recognized        BOOLEAN,
    ADD COLUMN similarity        DOUBLE PRECISION,
    ADD COLUMN matched_photo_id  BIGINT REFERENCES photo (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE photo
    DROP COLUMN matched_photo_id,
    DROP COLUMN similarity,
    DROP COLUMN recognized,
    DROP COLUMN analysis_status;
