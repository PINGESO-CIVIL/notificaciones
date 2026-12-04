package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"

	"notificaciones/internal/mailer"
	"notificaciones/internal/store"
	"notificaciones/models"
)

// NotificacionService define las operaciones de negocio del Gateway de Notificaciones
type NotificacionService interface {
	EnviarNotificacion(ctx context.Context, req models.NotificacionRequest, claveIdempotencia string) (models.Notificacion, bool, error)
	ListarNotificaciones(ctx context.Context) ([]models.Notificacion, error)
}

// NotificacionServiceImpl coordina validaciones, idempotencia, envío SMTP real y persistencia
type NotificacionServiceImpl struct {
	repo        store.NotificacionStore
	mailer      mailer.EmailSender
	muBloqueos  sync.Mutex
	bloqueosKey map[string]*sync.Mutex
}

// NuevoNotificacionService crea una instancia del servicio con repositorio y cliente de correo reales
func NuevoNotificacionService(repo store.NotificacionStore, sender mailer.EmailSender) *NotificacionServiceImpl {
	return &NotificacionServiceImpl{
		repo:        repo,
		mailer:      sender,
		bloqueosKey: make(map[string]*sync.Mutex),
	}
}

func (s *NotificacionServiceImpl) obtenerMutexClave(clave string) *sync.Mutex {
	s.muBloqueos.Lock()
	defer s.muBloqueos.Unlock()

	mtx, existe := s.bloqueosKey[clave]
	if !existe {
		mtx = &sync.Mutex{}
		s.bloqueosKey[clave] = mtx
	}
	return mtx
}

// EnviarNotificacion valida el payload, evita envíos duplicados, despacha vía SMTP y persiste en BD
func (s *NotificacionServiceImpl) EnviarNotificacion(
	ctx context.Context,
	req models.NotificacionRequest,
	claveIdempotencia string,
) (models.Notificacion, bool, error) {
	// Validaciones de campos requeridos y formato de correo electrónico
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

	if claveIdempotencia != "" {
		mtx := s.obtenerMutexClave(claveIdempotencia)
		mtx.Lock()
		defer mtx.Unlock()

		existente, encontrado, err := s.repo.ObtenerPorClaveIdempotencia(ctx, claveIdempotencia)
		if err != nil {
			return models.Notificacion{}, false, err
		}
		if encontrado {
			return existente, true, nil
		}
	}

	// Generar un UUIDv4 para la notificación
	id, err := generarUUIDv4()
	if err != nil {
		return models.Notificacion{}, false, err
	}

	// Intentar enviar el correo electrónico vía SMTP
	estado := "enviado"
	var errSMTP error
	if err := s.mailer.EnviarCorreo(ctx, req.Destinatario, req.Asunto, req.Cuerpo); err != nil {
		estado = "fallido"
		errSMTP = fmt.Errorf("%w: %v", models.ErrFalloEntregaSMTP, err)
	}

	// Crear el registro de notificación para persistirlo en la base de datos
	nueva := models.Notificacion{
		ID:            id,
		Destinatario:  req.Destinatario,
		Asunto:        req.Asunto,
		Cuerpo:        req.Cuerpo,
		Estado:        estado,
		FechaCreacion: time.Now().UTC(),
	}

	// Si el envío SMTP falló, se guarda el registro de auditoría sin quemar la Idempotency-Key
	// para permitir que un reintento del usuario vuelva a intentar el despacho
	clavePersistir := claveIdempotencia
	if errSMTP != nil {
		clavePersistir = ""
	}

	guardada, err := s.repo.Guardar(ctx, nueva, clavePersistir)
	if err != nil {
		return models.Notificacion{}, false, err
	}

	if errSMTP != nil {
		return guardada, false, models.ErrFalloEntregaSMTP
	}

	return guardada, false, nil
}

// ListarNotificaciones obtiene el historial persistido desde PostgreSQL
func (s *NotificacionServiceImpl) ListarNotificaciones(ctx context.Context) ([]models.Notificacion, error) {
	return s.repo.Listar(ctx)
}

// generarUUIDv4 genera un UUID versión 4 (aleatorio) y lo devuelve como string
func generarUUIDv4() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
