package adapters

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/joho/godotenv"

	"ezgrs/quinteto/server/internal/editorial"
)

//go:embed catalog_schema.sql
var catalogSchema string

//go:embed catalog_read.sql
var catalogRead string

var errCatalogNotImported = errors.New("catálogo ainda não importado. Execute ./cmd/catalog-import")

// DatabaseURL loads the optional local file without overriding the process environment.
func DatabaseURL() (string, error) {
	url, exists := os.LookupEnv("DATABASE_URL")
	if !exists {
		variables, err := godotenv.Read(".env")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", errors.New("não foi possível ler o arquivo .env")
		}
		url = variables["DATABASE_URL"]
	}
	url = strings.TrimSpace(url)
	if url == "" {
		return "", errors.New("defina DATABASE_URL para conectar ao Postgres")
	}
	return url, nil
}

func LoadPostgresCatalog(ctx context.Context, databaseURL string) (*editorial.Catalog, error) {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return nil, catalogDatabaseError("conectar ao Postgres", err)
	}
	defer conn.Close(ctx)

	document, err := readPostgresCatalog(ctx, conn)
	if err != nil {
		return nil, err
	}
	catalog, err := editorial.Load(bytes.NewReader(document))
	if err != nil {
		return nil, fmt.Errorf("validar catálogo do Postgres: %w", err)
	}
	return catalog, nil
}

// ImportPostgresCatalog inserts the initial catalog. It returns false for an identical repeat.
func ImportPostgresCatalog(ctx context.Context, databaseURL string, reader io.Reader) (bool, error) {
	document, err := editorial.Normalize(reader)
	if err != nil {
		return false, fmt.Errorf("validar catálogo de importação: %w", err)
	}
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return false, catalogDatabaseError("conectar ao Postgres", err)
	}
	defer conn.Close(ctx)

	tx, err := conn.Begin(ctx)
	if err != nil {
		return false, catalogDatabaseError("iniciar importação", err)
	}
	defer tx.Rollback(ctx)

	// Serialize first imports, including creation of the schema and tables.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7166761, 1)`); err != nil {
		return false, catalogDatabaseError("obter bloqueio da importação", err)
	}
	if _, err := tx.Exec(ctx, catalogSchema); err != nil {
		return false, catalogDatabaseError("preparar tabelas do catálogo", err)
	}

	stored, err := readPostgresCatalog(ctx, tx)
	switch {
	case err == nil:
		current, err := editorial.Normalize(bytes.NewReader(stored))
		if err != nil {
			return false, fmt.Errorf("validar catálogo existente: %w", err)
		}
		if !bytes.Equal(current, document) {
			return false, errors.New("o Postgres já contém um catálogo diferente. Os dados existentes foram preservados")
		}
		return false, nil
	case !errors.Is(err, errCatalogNotImported):
		return false, err
	}

	for _, insert := range catalogInserts {
		if _, err := tx.Exec(ctx, insert.statement, string(document)); err != nil {
			return false, catalogDatabaseError(insert.action, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, catalogDatabaseError("confirmar importação", err)
	}
	return true, nil
}

type catalogQueryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func readPostgresCatalog(ctx context.Context, db catalogQueryer) ([]byte, error) {
	var document []byte
	err := db.QueryRow(ctx, catalogRead).Scan(&document)
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return document, nil
	case errors.Is(err, pgx.ErrNoRows), errors.As(err, &pgErr) && pgErr.Code == "42P01":
		return nil, errCatalogNotImported
	default:
		return nil, catalogDatabaseError("ler catálogo do Postgres", err)
	}
}

// Connection errors may contain the database URL, and SQL errors may contain catalog answers.
func catalogDatabaseError(action string, err error) error {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%s: tempo limite excedido", action)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("%s: operação cancelada", action)
	case errors.As(err, &pgErr):
		return fmt.Errorf("%s: erro do Postgres (SQLSTATE %s)", action, pgErr.Code)
	default:
		return fmt.Errorf("%s: verifique DATABASE_URL, as credenciais e a disponibilidade do Postgres", action)
	}
}

var catalogInserts = []struct {
	action    string
	statement string
}{
	{
		"importar temas",
		`INSERT INTO quinteto.themes (id, title)
		SELECT DISTINCT entry->'theme'->>'id', entry->'theme'->>'title'
		FROM (
			SELECT jsonb_array_elements($1::jsonb->'daily')
			UNION ALL
			SELECT jsonb_array_elements($1::jsonb->'practice')
		) AS catalog_groups(entry)`,
	},
	{
		"importar desafios diários",
		`INSERT INTO quinteto.daily_challenges (date, theme_id)
		SELECT (entry->>'date')::date, entry->'theme'->>'id'
		FROM jsonb_array_elements($1::jsonb->'daily') AS challenges(entry)`,
	},
	{
		"importar grupos de treino",
		`INSERT INTO quinteto.practice_themes (theme_id, position)
		SELECT entry->'theme'->>'id', position
		FROM jsonb_array_elements($1::jsonb->'practice') WITH ORDINALITY AS practice(entry, position)`,
	},
	{
		"importar pistas",
		`WITH catalog_groups AS (
			SELECT (entry->>'date')::date AS daily_date, NULL::text AS practice_theme_id, entry->'clues' AS clues
			FROM jsonb_array_elements($1::jsonb->'daily') AS challenges(entry)
			UNION ALL
			SELECT NULL::date, entry->'theme'->>'id', entry->'clues'
			FROM jsonb_array_elements($1::jsonb->'practice') AS practice(entry)
		)
		INSERT INTO quinteto.clues (
			id, daily_date, practice_theme_id, position, relation, term, context, answer, alternates, explanation, sources
		)
		SELECT clue->>'id', catalog_groups.daily_date, catalog_groups.practice_theme_id, position,
			clue->>'relation', clue->>'term', clue->>'context', clue->>'answer',
			ARRAY(SELECT jsonb_array_elements_text(clue->'alternates')),
			clue->>'explanation', COALESCE(clue->'sources', '[]'::jsonb)
		FROM catalog_groups
		CROSS JOIN LATERAL jsonb_array_elements(catalog_groups.clues) WITH ORDINALITY AS ordered_clues(clue, position)`,
	},
	{
		"registrar a importação",
		`INSERT INTO quinteto.catalog_import (version) VALUES (($1::jsonb->>'version')::integer)`,
	},
}
