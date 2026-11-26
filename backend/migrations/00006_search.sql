-- +goose Up

-- search_normalize is the ONE normalization rule for search. It is applied
-- to the stored text (generated columns below) and to the user's query (in
-- the search SQL), so the two sides can never be normalized differently.
--   lowercase + strip accents   "Pokémon"          → "pokemon"
--   drop apostrophes            "Baldur's Gate"    → "baldurs gate"  (matches our slugs)
--   punctuation → one space     "CoD: MW III!"     → "cod mw 3"
--   roman → arabic numerals     "gta v" and "gta 5" both become "gta 5"
-- The output only contains [a-z0-9 ], which also means it can be put inside
-- a LIKE pattern without escaping % or _.
--
-- Declared IMMUTABLE so it can be used in generated columns. unaccent() is
-- only STABLE because its dictionary could in theory be edited; calling it
-- with an explicit, schema-qualified dictionary is the documented way to
-- treat it as immutable. If the dictionary ever changed, stored values would
-- go stale; `UPDATE products SET title = title` recomputes them.
-- +goose StatementBegin
CREATE FUNCTION search_normalize(s text) RETURNS text
LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE AS $$
DECLARE
    -- "i" and "x" are left out on purpose: in game titles they're a word
    -- ("I Am Bread") or a letter ("Xbox Series X|S") far more often than
    -- a numeral.
    roman  text[] := ARRAY['ii', 'iii', 'iv', 'v', 'vi', 'vii', 'viii', 'ix'];
    arabic text[] := ARRAY['2', '3', '4', '5', '6', '7', '8', '9'];
BEGIN
    s := lower(public.unaccent('public.unaccent'::regdictionary, s));
    s := regexp_replace(s, '[''’]', '', 'g');
    s := regexp_replace(s, '[^a-z0-9]+', ' ', 'g');
    FOR i IN 1 .. array_length(roman, 1) LOOP
        -- \m and \M are Postgres regex word boundaries: only whole words
        -- change, so "vivid" stays "vivid".
        s := regexp_replace(s, '\m' || roman[i] || '\M', arabic[i], 'g');
    END LOOP;
    RETURN trim(s);
END
$$;
-- +goose StatementEnd

-- array_to_string is STABLE in general (element types like dates print
-- differently depending on settings), but for text[] the output is fixed,
-- so this wrapper can safely be IMMUTABLE.
CREATE FUNCTION search_document(title text, aliases text[]) RETURNS text
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT search_normalize(title || ' ' || array_to_string(aliases, ' '))
$$;

-- Generated columns so normalized text can never be stale or forgotten by
-- whoever inserts a product (the seeder today, an admin tool later).
--   search_name: the game's name without platform/region ("elden ring"),
--                derived from game_group. Used for exact matches and for
--                "did you mean".
--   search_doc:  SKU title + aliases ("elden ring pc steam key global er").
--                Everything we match against, so "elden ring xbox" works.
ALTER TABLE products
    ADD COLUMN search_name text NOT NULL
        GENERATED ALWAYS AS (search_normalize(replace(game_group, '-', ' '))) STORED,
    ADD COLUMN search_doc text NOT NULL
        GENERATED ALWAYS AS (search_document(title, search_aliases)) STORED;

-- One GIN trigram index serves every matching rule in the search query:
-- LIKE '%q%' (substring/prefix) and the <% word-similarity operator.
CREATE INDEX products_search_doc_trgm_idx ON products USING gin (search_doc gin_trgm_ops);

-- Zero-result searches, so we can see what people look for and don't find
-- (missing games, aliases to add). Only full searches are logged, not every
-- autocomplete keystroke.
CREATE TABLE search_queries (
    id           bigserial PRIMARY KEY,
    q            text NOT NULL,
    normalized   text NOT NULL,
    result_count integer NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE search_queries;
DROP INDEX products_search_doc_trgm_idx;
ALTER TABLE products DROP COLUMN search_doc, DROP COLUMN search_name;
DROP FUNCTION search_document(text, text[]);
DROP FUNCTION search_normalize(text);
