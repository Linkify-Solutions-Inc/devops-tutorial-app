-- The contacts table starts life with a single "name" column on purpose.
-- Part 5 of the course splits it into given_name / family_name via a zero
-- downtime expand/contract migration, so the initial schema must NOT pre-split
-- it. The "greeting" column is filled in asynchronously by the worker.
CREATE TABLE contacts (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL,
    greeting   TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
