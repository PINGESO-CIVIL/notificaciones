package store

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"notificaciones/models"
)

// TestPostgresStoreSinConexion verifica que el repositorio PostgresStore maneje correctamente la ausencia de conexión a la base de datos
func TestPostgresStoreSinConexion(t *testing.T) {
	ctx := context.Background()
	repo := NuevoPostgresStore(nil)

	if _, err := repo.Guardar(ctx, models.Notificacion{}, ""); err == nil {
		t.Error("se esperaba error cuando db es nil en Guardar")
	}

	if _, ok, err := repo.ObtenerPorClaveIdempotencia(ctx, "clave"); err != nil || ok {
		t.Errorf("se esperaba (false, nil) con db nil, obtuve (%v, %v)", ok, err)
	}

	if _, err := repo.Listar(ctx); err == nil {
		t.Error("se esperaba error cuando db es nil en Listar")
	}
}

// TestPostgresStorePersistenciaEIdempotencia verifica que el repositorio PostgresStore persista correctamente y respete la idempotencia
func TestPostgresStorePersistenciaEIdempotencia(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}

	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5440/notificaciones_db?sslmode=disable"
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Skip("no se pudo abrir pgx")
	}
	defer func() { _ = db.Close() }()

	if err := db.Ping(); err != nil {
		t.Skipf("PostgreSQL no disponible para test de store: %v", err)
	}

	ctx := context.Background()
	const claveTest = "store-unit-idem-key-999"
	_, _ = db.ExecContext(ctx, "DELETE FROM notificaciones WHERE idempotency_key = $1", claveTest)
	defer func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM notificaciones WHERE idempotency_key = $1", claveTest)
	}()

	repo := NuevoPostgresStore(db)
	notif := models.Notificacion{
		ID:            "99999999-9999-4999-8999-999999999999",
		Destinatario:  "store@usach.cl",
		Asunto:        "Test PostgresStore",
		Cuerpo:        "Persistencia real",
		Estado:        "enviado",
		FechaCreacion: time.Now().UTC().Truncate(time.Millisecond),
	}

	guardada, err := repo.Guardar(ctx, notif, claveTest)
	if err != nil {
		t.Fatalf("error guardando en PostgreSQL: %v", err)
	}

	if guardada.ID != notif.ID {
		t.Errorf("esperaba ID %s, obtuve %s", notif.ID, guardada.ID)
	}

	// Reintento con la misma clave debe retornar el registro existente
	duplicada := notif
	duplicada.ID = "88888888-8888-4888-8888-888888888888"
	recuperada, err := repo.Guardar(ctx, duplicada, claveTest)
	if err != nil {
		t.Fatalf("error en reintento idempotente: %v", err)
	}

	if recuperada.ID != notif.ID {
		t.Errorf("idempotencia falló: esperaba %s, obtuve %s", notif.ID, recuperada.ID)
	}

	encontrada, ok, err := repo.ObtenerPorClaveIdempotencia(ctx, claveTest)
	if err != nil || !ok || encontrada.ID != notif.ID {
		t.Fatalf("error consultando por clave: ok=%v, id=%s, err=%v", ok, encontrada.ID, err)
	}

	lista, err := repo.Listar(ctx)
	if err != nil {
		t.Fatalf("error listando notificaciones: %v", err)
	}

	if len(lista) == 0 {
		t.Error("se esperaba al menos una notificación en el listado")
	}
}
