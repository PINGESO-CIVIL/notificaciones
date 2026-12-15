package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"notificaciones/models"
)

// urlBaseDatosPrueba obtiene la cadena de conexión para pruebas contra PostgreSQL real
func urlBaseDatosPrueba() string {
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}
	if url := os.Getenv("DATABASE_URL"); url != "" {
		return url
	}
	return "postgres://postgres:postgres@localhost:5440/notificaciones_db?sslmode=disable"
}

// TestPostgresStoreSinConexion verifica que el repositorio PostgresStore maneje correctamente la ausencia de conexión a la base de datos
func TestPostgresStoreSinConexion(t *testing.T) {
	ctx := context.Background()
	repo := NuevoPostgresStore(nil)

	if _, err := repo.Guardar(ctx, models.Notificacion{}, ""); !errors.Is(err, ErrSinConexion) {
		t.Errorf("se esperaba ErrSinConexion en Guardar, obtuve %v", err)
	}

	if _, ok, err := repo.ObtenerPorClaveIdempotencia(ctx, "clave"); err != nil || ok {
		t.Errorf("se esperaba (false, nil) con pool nil, obtuve (%v, %v)", ok, err)
	}

	if _, err := repo.Listar(ctx); !errors.Is(err, ErrSinConexion) {
		t.Errorf("se esperaba ErrSinConexion en Listar, obtuve %v", err)
	}
}

// TestAUUIDRechazaIdentificadorInvalido verifica que un ID no UUID se rechace antes de llegar a la base de datos
func TestAUUIDRechazaIdentificadorInvalido(t *testing.T) {
	if _, err := aUUID("no-es-uuid"); err == nil {
		t.Error("se esperaba error con un identificador que no es UUID")
	}

	if _, err := aUUID("99999999-9999-4999-8999-999999999999"); err != nil {
		t.Errorf("no se esperaba error con un UUID válido: %v", err)
	}
}

// TestPostgresStorePersistenciaEIdempotencia verifica que el repositorio PostgresStore persista correctamente y respete la idempotencia
func TestPostgresStorePersistenciaEIdempotencia(t *testing.T) {
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, urlBaseDatosPrueba())
	if err != nil {
		t.Skipf("no se pudo crear pool pgx: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("PostgreSQL no disponible para test de store: %v", err)
	}

	const claveTest = "store-unit-idem-key-999"
	limpiar := func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM notificaciones WHERE clave_idempotencia = $1", claveTest)
	}
	limpiar()
	defer limpiar()

	repo := NuevoPostgresStore(pool)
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

	var auditorias int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM auditoria_notificaciones WHERE notificacion_id = $1", notif.ID).Scan(&auditorias); err != nil {
		t.Fatalf("error consultando auditoría: %v", err)
	}
	if auditorias != 1 {
		t.Errorf("se esperaba exactamente 1 registro de auditoría, hay %d", auditorias)
	}

	lista, err := repo.Listar(ctx)
	if err != nil {
		t.Fatalf("error listando notificaciones: %v", err)
	}

	if len(lista) == 0 {
		t.Error("se esperaba al menos una notificación en el listado")
	}
}
