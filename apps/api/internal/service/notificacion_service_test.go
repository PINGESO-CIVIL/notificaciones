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

// EnviarCorreo simula el envío de correo electrónico. Si fallar es true, devuelve un error; de lo contrario, incrementa el contador de envíos.
func (m *mailerMock) EnviarCorreo(_ context.Context, _, _, _ string) error {
	if m.fallar {
		return errors.New("connection refused")
	}
	m.envios++
	return nil
}

// TestNotificacionServiceEnvioYValidaciones prueba el flujo completo de validación, envío y persistencia de notificaciones, incluyendo idempotencia y manejo de errores SMTP.
func TestNotificacionServiceEnvioYValidaciones(t *testing.T) {
	ctx := context.Background()
	mm := &mailerMock{}
	servicio := NuevoNotificacionService(store.NuevoMemoriaStore(), mm)

	if _, _, err := servicio.EnviarNotificacion(ctx, models.NotificacionRequest{}, ""); !errors.Is(err, models.ErrDatosInvalidos) {
		t.Errorf("esperaba ErrDatosInvalidos, obtuve %v", err)
	}

	if _, _, err := servicio.EnviarNotificacion(ctx, models.NotificacionRequest{
		Destinatario: "correo-invalido",
		Asunto:       "Asunto",
		Cuerpo:       "Cuerpo",
	}, ""); !errors.Is(err, models.ErrCorreoInvalido) {
		t.Errorf("esperaba ErrCorreoInvalido, obtuve %v", err)
	}

	reqValida := models.NotificacionRequest{
		Destinatario: "destino@usach.cl",
		Asunto:       "Prueba Hito 2",
		Cuerpo:       "Mensaje real",
	}

	primera, repetida1, err := servicio.EnviarNotificacion(ctx, reqValida, "idem-h2")
	if err != nil || repetida1 || primera.Estado != "enviado" {
		t.Fatalf("primer envío falló: repetida=%v, estado=%s, err=%v", repetida1, primera.Estado, err)
	}

	segunda, repetida2, err := servicio.EnviarNotificacion(ctx, reqValida, "idem-h2")
	if err != nil || !repetida2 || primera.ID != segunda.ID || mm.envios != 1 {
		t.Fatalf("idempotencia falló: repetida=%v, envios=%d, err=%v", repetida2, mm.envios, err)
	}

	// Simular caída de SMTP: debe fallar con ErrFalloEntregaSMTP sin quemar la clave
	mm.fallar = true
	if _, _, err = servicio.EnviarNotificacion(ctx, reqValida, "idem-fallo"); !errors.Is(err, models.ErrFalloEntregaSMTP) {
		t.Errorf("esperaba ErrFalloEntregaSMTP, obtuve %v", err)
	}

	// Al recuperarse SMTP, el reintento con la misma clave debe enviar el correo efectivamente
	mm.fallar = false
	recuperada, repetidaRecuperada, err := servicio.EnviarNotificacion(ctx, reqValida, "idem-fallo")
	if err != nil || repetidaRecuperada || recuperada.Estado != "enviado" {
		t.Fatalf("reintento tras fallo SMTP debió enviarse: repetida=%v, estado=%s, err=%v", repetidaRecuperada, recuperada.Estado, err)
	}
}
