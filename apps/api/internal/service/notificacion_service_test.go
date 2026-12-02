package service

import (
	"context"
	"errors"
	"testing"

	"notificaciones/internal/store"
	"notificaciones/models"
)

// TestNotificacionServiceEnvioYValidaciones verifica que el NotificacionService maneje correctamente los envíos y las validaciones.
func TestNotificacionServiceEnvioYValidaciones(t *testing.T) {
	ctx := context.Background()
	servicio := NuevoNotificacionService(store.NuevoMemoriaStore())

	// Validar error por campos vacíos
	_, _, err := servicio.EnviarNotificacion(ctx, models.NotificacionRequest{}, "")
	if !errors.Is(err, models.ErrDatosInvalidos) {
		t.Errorf("esperaba ErrDatosInvalidos, obtuve %v", err)
	}

	// Validar error por correo inválido
	_, _, err = servicio.EnviarNotificacion(ctx, models.NotificacionRequest{
		Destinatario: "correo-invalido",
		Asunto:       "Asunto",
		Cuerpo:       "Cuerpo",
	}, "")
	if !errors.Is(err, models.ErrCorreoInvalido) {
		t.Errorf("esperaba ErrCorreoInvalido, obtuve %v", err)
	}

	// Envío exitoso e idempotencia
	reqValida := models.NotificacionRequest{
		Destinatario: "destino@usach.cl",
		Asunto:       "Prueba Hito 1",
		Cuerpo:       "Mensaje simulado",
	}

	primera, repetida1, err := servicio.EnviarNotificacion(ctx, reqValida, "idem-123")
	if err != nil || repetida1 {
		t.Fatalf("primer envío falló o marcó repetido: repetida=%v, err=%v", repetida1, err)
	}

	segunda, repetida2, err := servicio.EnviarNotificacion(ctx, reqValida, "idem-123")
	if err != nil || !repetida2 {
		t.Fatalf("segundo envío debía marcar repetido: repetida=%v, err=%v", repetida2, err)
	}
	if primera.ID != segunda.ID {
		t.Errorf("idempotencia falló: IDs distintos (%s vs %s)", primera.ID, segunda.ID)
	}
}
