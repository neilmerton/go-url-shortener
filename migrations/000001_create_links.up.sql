CREATE TABLE links (
    id bigserial PRIMARY KEY,
    short_code text NOT NULL UNIQUE,
    long_url text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
