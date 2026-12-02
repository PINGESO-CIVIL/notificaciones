package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"notificaciones/internal/store"
	"notificaciones/models"
)

// NotificacionService define las operaciones de negocio del Gateway de Notificaciones.
type NotificacionService interface {
	EnviarNotificacion(ctx context.Context, req models.NotificacionRequest, claveIdempotencia string) (models.Notificacion, bool, error)
	ListarNotificaciones(ctx context.Context) ([]models.Notificacion, error)
}

// NotificacionServiceImpl implementa las reglas de negocio sobre NotificacionStore.
type NotificacionServiceImpl struct {
	repo store.NotificacionStore
}

// NuevoNotificacionService crea una instancia del servicio de notificaciones.
func NuevoNotificacionService(repo store.NotificacionStore) *NotificacionServiceImpl {
	return &NotificacionServiceImpl{repo: repo}
}

// EnviarNotificacion valida el payload, verifica idempotencia y registra el envío simulado.
func (s *NotificacionServiceImpl) EnviarNotificacion(
	ctx context.Context,
	req models.NotificacionRequest,
	claveIdempotencia string,
) (models.Notificacion, bool, error) {
	// Limpiar espacios en blanco y validar campos obligatorios
	req.Destinatario = strings.TrimSpace(req.Destinatario)
	req.Asunto = strings.TrimSpace(req.Asunto)
	req.Cuerpo = strings.TrimSpace(req.Cuerpo)
	claveIdempotencia = strings.TrimSpace(claveIdempotencia)

	if req.Destinatario == "" || req.Asunto == "" || req.Cuerpo == "" {
		return models.Notificacion{}, false, models.ErrDatosInvalidos
	}

	if _, err := mail.ParseAddress(req.Destinatario); err != nil {
		return models.Notificacion{}, false, models.ErrCorreoInvalido
	}

	// Verificar si ya existe una notificación con la misma clave de idempotencia
	if claveIdempotencia != "" {
		existente, encontrado, err := s.repo.ObtenerPorClaveIdempotencia(ctx, claveIdempotencia)
		if err != nil {
			return models.Notificacion{}, false, err
		}
		if encontrado {
			return existente, true, nil
		}
	}

	id, err := generarUUIDv4()
	if err != nil {
		return models.Notificacion{}, false, err
	}

	// Crear la nueva notificación con estado simulado
	nueva := models.Notificacion{
		ID:            id,
		Destinatario:  req.Destinatario,
		Asunto:        req.Asunto,
		Cuerpo:        req.Cuerpo,
		Estado:        "enviado_mock",
		FechaCreacion: time.Now().UTC(),
	}

	guardada, err := s.repo.Guardar(ctx, nueva, claveIdempotencia)
	if err != nil {
		return models.Notificacion{}, false, err
	}

	return guardada, false, nil
}

// ListarNotificaciones obtiene el historial desde el repositorio.
func (s *NotificacionServiceImpl) ListarNotificaciones(ctx context.Context) ([]models.Notificacion, error) {
	return s.repo.Listar(ctx)
}

// generarUUIDv4 genera un UUID versión 4 aleatorio.
func generarUUIDv4() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
