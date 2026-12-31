CREATE SCHEMA IF NOT EXISTS quinteto;

CREATE TABLE IF NOT EXISTS quinteto.themes (
    id text PRIMARY KEY,
    title text NOT NULL
);

CREATE TABLE IF NOT EXISTS quinteto.daily_challenges (
    date date PRIMARY KEY,
    theme_id text NOT NULL REFERENCES quinteto.themes (id)
);

CREATE TABLE IF NOT EXISTS quinteto.practice_themes (
    theme_id text PRIMARY KEY REFERENCES quinteto.themes (id),
    position integer NOT NULL UNIQUE CHECK (position > 0)
);

CREATE TABLE IF NOT EXISTS quinteto.clues (
    id text PRIMARY KEY,
    daily_date date REFERENCES quinteto.daily_challenges (date),
    practice_theme_id text REFERENCES quinteto.practice_themes (theme_id),
    position integer NOT NULL CHECK (position > 0),
    relation text NOT NULL CHECK (relation IN ('synonym', 'antonym')),
    term text NOT NULL,
    context text NOT NULL,
    answer text NOT NULL,
    alternates text[] NOT NULL DEFAULT '{}',
    explanation text NOT NULL,
    sources jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(sources) = 'array'),
    CHECK ((daily_date IS NULL) <> (practice_theme_id IS NULL)),
    UNIQUE (daily_date, position),
    UNIQUE (practice_theme_id, position)
);

CREATE TABLE IF NOT EXISTS quinteto.catalog_import (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    version integer NOT NULL
);
