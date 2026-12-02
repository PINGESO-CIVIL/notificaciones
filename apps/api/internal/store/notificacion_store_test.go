package store

import (
	"context"
	"testing"
	"time"

	"notificaciones/models"
)

// TestMemoriaStoreOperacionesYIdempotencia verifica que el MemoriaStore funcione correctamente y que la idempotencia se mantenga.
func TestMemoriaStoreOperacionesYIdempotencia(t *testing.T) {
	ctx := context.Background()
	repo := NuevoMemoriaStore()

	// Verificar que existan registros mock iniciales
	iniciales, err := repo.Listar(ctx)
	if err != nil {
		t.Fatalf("Error listando iniciales: %v", err)
	}
	if len(iniciales) == 0 {
		t.Fatal("Se esperaban registros mock iniciales")
	}

	// Guardar una notificación y luego recuperarla por clave de idempotencia
	notif := models.Notificacion{
		ID:            "33333333-3333-4333-8333-333333333333",
		Destinatario:  "prueba@usach.cl",
		Asunto:        "Test Store",
		Cuerpo:        "Contenido",
		Estado:        "enviado_mock",
		FechaCreacion: time.Now().UTC(),
	}

	guardada, err := repo.Guardar(ctx, notif, "clave-unica-1")
	if err != nil {
		t.Fatalf("Error guardando: %v", err)
	}
	if guardada.ID != notif.ID {
		t.Errorf("Se esperaba ID %s, obtuve %s", notif.ID, guardada.ID)
	}

	recuperada, ok, err := repo.ObtenerPorClaveIdempotencia(ctx, "clave-unica-1")
	if err != nil || !ok {
		t.Fatalf("Se esperaba encontrar notificación por clave de idempotencia (ok=%v, err=%v)", ok, err)
	}
	if recuperada.ID != notif.ID {
		t.Errorf("ID recuperado no coincide: %s", recuperada.ID)
	}
}
