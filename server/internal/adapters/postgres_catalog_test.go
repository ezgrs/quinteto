package adapters

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"ezgrs/quinteto/server/internal/editorial"
)

func TestDatabaseURL(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "")
	if err := os.Unsetenv("DATABASE_URL"); err != nil {
		t.Fatal(err)
	}
	if _, err := DatabaseURL(); err == nil {
		t.Fatal("DATABASE_URL deve ser obrigatória")
	}
	const fileURL = "postgresql://localhost/quinteto_local"
	if err := os.WriteFile(".env", []byte("DATABASE_URL="+fileURL+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if url, err := DatabaseURL(); err != nil || url != fileURL {
		t.Fatal("DATABASE_URL deve ser lida do .env")
	}
	const processURL = "postgresql://localhost/quinteto_processo"
	t.Setenv("DATABASE_URL", processURL)
	if url, err := DatabaseURL(); err != nil || url != processURL {
		t.Fatal("a variável do processo deve prevalecer sobre o .env")
	}
}

func TestPostgresConnectionErrorOmitsCredentials(t *testing.T) {
	const password = "quinteto-test-secret"
	_, err := LoadPostgresCatalog(t.Context(), "postgresql://test:"+password+"@localhost:invalid/quinteto")
	if err == nil || strings.Contains(err.Error(), password) {
		t.Fatal("a falha de conexão deve ocultar as credenciais")
	}
}

func TestPostgresCatalogImport(t *testing.T) {
	url := os.Getenv("QUINTETO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("defina QUINTETO_TEST_DATABASE_URL para um Postgres descartável")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(catalogDatabaseError("conectar ao Postgres de teste", err))
	}
	defer conn.Close(ctx)
	var schemaExists bool
	if err := conn.QueryRow(ctx, `SELECT to_regnamespace('quinteto') IS NOT NULL`).Scan(&schemaExists); err != nil || schemaExists {
		t.Fatalf("a integração exige um banco de teste sem o esquema quinteto (erro: %v)", err)
	}

	if _, err := LoadPostgresCatalog(ctx, url); !errors.Is(err, errCatalogNotImported) {
		t.Fatalf("banco vazio deve pedir importação: %v", err)
	}
	source, err := os.ReadFile("../../../testdata/catalog-fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	expected, err := editorial.Normalize(bytes.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}

	// Force a failure after the groups have been inserted to exercise transaction rollback.
	if _, err := conn.Exec(ctx, catalogSchema); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `ALTER TABLE quinteto.clues ADD CONSTRAINT reject_test_clues CHECK (false)`); err != nil {
		t.Fatal(err)
	}
	if imported, err := ImportPostgresCatalog(ctx, url, bytes.NewReader(source)); imported || err == nil {
		t.Fatalf("carga com erro de SQL deveria falhar: importado=%t, erro=%v", imported, err)
	}
	var empty bool
	if err := conn.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM quinteto.themes)
		AND NOT EXISTS (SELECT 1 FROM quinteto.daily_challenges)
		AND NOT EXISTS (SELECT 1 FROM quinteto.practice_themes)
		AND NOT EXISTS (SELECT 1 FROM quinteto.clues)
		AND NOT EXISTS (SELECT 1 FROM quinteto.catalog_import)`).Scan(&empty); err != nil || !empty {
		t.Fatalf("a carga com erro deixou registros: %v", err)
	}
	if _, err := conn.Exec(ctx, `ALTER TABLE quinteto.clues DROP CONSTRAINT reject_test_clues`); err != nil {
		t.Fatal(err)
	}

	if imported, err := ImportPostgresCatalog(ctx, url, bytes.NewReader(source)); !imported || err != nil {
		t.Fatalf("a carga inicial deveria importar o catálogo: importado=%t, erro=%v", imported, err)
	}
	document, err := readPostgresCatalog(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := editorial.Normalize(bytes.NewReader(document))
	if err != nil || !bytes.Equal(expected, actual) {
		t.Fatalf("o catálogo relacional deve corresponder ao documento original: %v", err)
	}
	if imported, err := ImportPostgresCatalog(ctx, url, bytes.NewReader(source)); imported || err != nil {
		t.Fatalf("repetição idêntica deveria preservar os registros: importado=%t, erro=%v", imported, err)
	}
	before, err := LoadPostgresCatalog(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	date, _, _, _, _ := before.Summary()
	original, _ := before.Challenge(date)
	newTitle := original.Theme.Title + " (revisado)"
	if _, err := conn.Exec(ctx, `UPDATE quinteto.themes SET title = $1 WHERE id = $2`, newTitle, original.Theme.ID); err != nil {
		t.Fatal(err)
	}
	if imported, err := ImportPostgresCatalog(ctx, url, bytes.NewReader(source)); imported || err == nil || !strings.Contains(err.Error(), "catálogo diferente") {
		t.Fatalf("a importação deve rejeitar um catálogo diferente: importado=%t, erro=%v", imported, err)
	}
	after, err := LoadPostgresCatalog(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	oldChallenge, _ := before.Challenge(date)
	newChallenge, _ := after.Challenge(date)
	if oldChallenge.Theme.Title != original.Theme.Title || newChallenge.Theme.Title != newTitle {
		t.Fatal("a leitura deve preservar a edição e não alterar a cópia já carregada")
	}
}
