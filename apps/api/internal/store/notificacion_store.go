package store

import (
	"context"
	"sync"
	"time"

	"notificaciones/models"
)

// NotificacionStore define el contrato de persistencia de notificaciones
type NotificacionStore interface {
	Guardar(ctx context.Context, notif models.Notificacion, claveIdempotencia string) (models.Notificacion, error)
	ObtenerPorClaveIdempotencia(ctx context.Context, clave string) (models.Notificacion, bool, error)
	Listar(ctx context.Context) ([]models.Notificacion, error)
}

// MemoriaStore implementa NotificacionStore en memoria con datos simulados para el Hito 1
type MemoriaStore struct {
	mu             sync.RWMutex
	notificaciones []models.Notificacion
	idempotencia   map[string]models.Notificacion
}

// NuevoMemoriaStore inicializa el repositorio en memoria con registros mock de ejemplo
func NuevoMemoriaStore() *MemoriaStore {
	base := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	mocksIniciales := []models.Notificacion{
		{
			ID:            "11111111-1111-4111-8111-111111111111",
			Destinatario:  "estudiante@usach.cl",
			Asunto:        "Confirmación de reserva de laboratorio",
			Cuerpo:        "Su reserva en el módulo 3 ha sido confirmada.",
			Estado:        "enviado_mock",
			FechaCreacion: base,
		},
		{
			ID:            "22222222-2222-4222-8222-222222222222",
			Destinatario:  "docente@usach.cl",
			Asunto:        "Notificación de entrega Hito 1",
			Cuerpo:        "El Grupo 10 ha publicado su contrato OpenAPI.",
			Estado:        "enviado_mock",
			FechaCreacion: base.Add(15 * time.Minute),
		},
	}

	return &MemoriaStore{
		notificaciones: mocksIniciales,
		idempotencia:   make(map[string]models.Notificacion),
	}
}

// Guardar almacena una notificación en memoria y respeta la idempotencia si se proporciona una clave
func (m *MemoriaStore) Guardar(_ context.Context, notif models.Notificacion, claveIdempotencia string) (models.Notificacion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if claveIdempotencia != "" {
		if existente, ok := m.idempotencia[claveIdempotencia]; ok {
			return existente, nil
		}
		m.idempotencia[claveIdempotencia] = notif
	}

	m.notificaciones = append([]models.Notificacion{notif}, m.notificaciones...)
	return notif, nil
}

// ObtenerPorClaveIdempotencia busca una notificación previamente guardada usando la clave de idempotencia
func (m *MemoriaStore) ObtenerPorClaveIdempotencia(_ context.Context, clave string) (models.Notificacion, bool, error) {
	if clave == "" {
		return models.Notificacion{}, false, nil
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	notif, existe := m.idempotencia[clave]
	return notif, existe, nil
}

// Listar devuelve todas las notificaciones almacenadas en memoria
func (m *MemoriaStore) Listar(_ context.Context) ([]models.Notificacion, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	copia := make([]models.Notificacion, len(m.notificaciones))
	copy(copia, m.notificaciones)
	return copia, nil
}
