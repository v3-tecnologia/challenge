-- +goose Up
CREATE TABLE gyroscope (
    id           BIGSERIAL PRIMARY KEY,
    device_id    TEXT             NOT NULL,
    x            DOUBLE PRECISION NOT NULL,
    y            DOUBLE PRECISION NOT NULL,
    z            DOUBLE PRECISION NOT NULL,
    collected_at TIMESTAMPTZ      NOT NULL,
    created_at   TIMESTAMPTZ      NOT NULL DEFAULT now(),
    CONSTRAINT uq_gyroscope_device_time UNIQUE (device_id, collected_at)
);

CREATE TABLE gps (
    id           BIGSERIAL PRIMARY KEY,
    device_id    TEXT             NOT NULL,
    latitude     DOUBLE PRECISION NOT NULL,
    longitude    DOUBLE PRECISION NOT NULL,
    collected_at TIMESTAMPTZ      NOT NULL,
    created_at   TIMESTAMPTZ      NOT NULL DEFAULT now(),
    CONSTRAINT uq_gps_device_time UNIQUE (device_id, collected_at)
);

CREATE TABLE photo (
    id           BIGSERIAL PRIMARY KEY,
    device_id    TEXT        NOT NULL,
    storage_key  TEXT        NOT NULL,
    content_type TEXT        NOT NULL,
    size_bytes   BIGINT      NOT NULL,
    collected_at TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_photo_device_time UNIQUE (device_id, collected_at)
);

-- +goose Down
DROP TABLE photo;
DROP TABLE gps;
DROP TABLE gyroscope;
