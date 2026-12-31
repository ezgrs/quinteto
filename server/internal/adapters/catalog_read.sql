WITH grouped_clues AS (
    SELECT daily_date, practice_theme_id,
        jsonb_agg(jsonb_build_object(
            'id', id,
            'relation', relation,
            'term', term,
            'context', context,
            'answer', answer,
            'alternates', alternates,
            'explanation', explanation,
            'sources', sources
        ) ORDER BY position) AS clues
    FROM quinteto.clues
    GROUP BY daily_date, practice_theme_id
)
SELECT jsonb_build_object(
    'version', imported.version,
    'daily', (
        SELECT jsonb_agg(jsonb_build_object(
            'date', to_char(challenge.date, 'YYYY-MM-DD'),
            'theme', jsonb_build_object('id', theme.id, 'title', theme.title),
            'clues', COALESCE(grouped_clues.clues, '[]'::jsonb)
        ) ORDER BY challenge.date)
        FROM quinteto.daily_challenges AS challenge
        JOIN quinteto.themes AS theme ON theme.id = challenge.theme_id
        LEFT JOIN grouped_clues ON grouped_clues.daily_date = challenge.date
    ),
    'practice', (
        SELECT jsonb_agg(jsonb_build_object(
            'theme', jsonb_build_object('id', theme.id, 'title', theme.title),
            'clues', COALESCE(grouped_clues.clues, '[]'::jsonb)
        ) ORDER BY practice.position)
        FROM quinteto.practice_themes AS practice
        JOIN quinteto.themes AS theme ON theme.id = practice.theme_id
        LEFT JOIN grouped_clues ON grouped_clues.practice_theme_id = practice.theme_id
    )
)
FROM quinteto.catalog_import AS imported
WHERE imported.singleton;
