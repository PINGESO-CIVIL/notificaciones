package service

import (
	"context"
	"errors"
	"testing"

	"notificaciones/internal/store"
	"notificaciones/models"
)

type mailerMock struct {
	fallar bool
	envios int
}

// EnviarCorreo simula el envío de un correo electrónico, incrementando el contador de envíos y devolviendo un error si se ha configurado para fallar
func (m *mailerMock) EnviarCorreo(_ context.Context, _, _, _ string) error {
	if m.fallar {
		return errors.New("connection refused")
	}
	m.envios++
	return nil
}

// TestNotificacionServiceEnvioYValidaciones verifica que el servicio de notificaciones maneje correctamente los errores de validación y la idempotencia
func TestNotificacionServiceEnvioYValidaciones(t *testing.T) {
	ctx := context.Background()
	mm := &mailerMock{}
	servicio := NuevoNotificacionService(store.NuevoMemoriaStore(), mm)

	// Verificar errores de validación
	if _, _, err := servicio.EnviarNotificacion(ctx, models.NotificacionRequest{}, ""); !errors.Is(err, models.ErrDatosInvalidos) {
		t.Errorf("Se esperaba ErrDatosInvalidos, obtuve %v", err)
	}

	if _, _, err := servicio.EnviarNotificacion(ctx, models.NotificacionRequest{
		Destinatario: "correo-invalido",
		Asunto:       "Asunto",
		Cuerpo:       "Cuerpo",
	}, ""); !errors.Is(err, models.ErrCorreoInvalido) {
		t.Errorf("Se esperaba ErrCorreoInvalido, obtuve %v", err)
	}

	// Verificar idempotencia y flujo completo
	reqValida := models.NotificacionRequest{
		Destinatario: "destino@usach.cl",
		Asunto:       "Prueba Hito 2",
		Cuerpo:       "Mensaje real",
	}

	primera, repetida1, err := servicio.EnviarNotificacion(ctx, reqValida, "idem-h2")
	if err != nil || repetida1 || primera.Estado != "enviado" {
		t.Fatalf("Primer envío falló: repetida=%v, estado=%s, err=%v", repetida1, primera.Estado, err)
	}

	segunda, repetida2, err := servicio.EnviarNotificacion(ctx, reqValida, "idem-h2")
	if err != nil || !repetida2 || primera.ID != segunda.ID || mm.envios != 1 {
		t.Fatalf("Idempotencia falló: repetida=%v, envios=%d, err=%v", repetida2, mm.envios, err)
	}

	// Simular caída de SMTP
	mm.fallar = true
	_, _, err = servicio.EnviarNotificacion(ctx, reqValida, "idem-fallo")
	if !errors.Is(err, models.ErrFalloEntregaSMTP) {
		t.Errorf("esperaba ErrFalloEntregaSMTP, obtuve %v", err)
	}
}
