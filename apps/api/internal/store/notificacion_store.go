package store

import (
	"context"
	"errors"

	"notificaciones/models"
)

// ErrSinConexion indica que el repositorio no tiene una conexión a base de datos inicializada
var ErrSinConexion = errors.New("conexión a base de datos no inicializada")

// NotificacionStore define el contrato de persistencia de notificaciones
type NotificacionStore interface {
	Guardar(ctx context.Context, notif models.Notificacion, claveIdempotencia string) (models.Notificacion, error)
	ObtenerPorClaveIdempotencia(ctx context.Context, clave string) (models.Notificacion, bool, error)
	Listar(ctx context.Context) ([]models.Notificacion, error)
}
