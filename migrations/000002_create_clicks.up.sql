CREATE TABLE clicks (
    id bigserial PRIMARY KEY,
    link_id bigint NOT NULL REFERENCES links (id) ON DELETE CASCADE,
    clicked_at timestamptz NOT NULL DEFAULT now(),
    referrer text,
    user_agent text
);

CREATE INDEX clicks_link_id_idx ON clicks (link_id);
