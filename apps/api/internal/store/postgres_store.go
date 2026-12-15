package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"notificaciones/internal/repository"
	"notificaciones/models"
)

const (
	limiteListado   = 100
	accionCrear     = "CREAR_NOTIFICACION"
	actorPorDefecto = "gateway-notificaciones"
)

// PostgresStore persiste notificaciones y auditoría en PostgreSQL usando las consultas generadas por sqlc
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NuevoPostgresStore crea una instancia del repositorio PostgreSQL
func NuevoPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// Guardar persiste una notificación y su auditoría en una única transacción pgx,
// evitando duplicados por clave de idempotencia
func (p *PostgresStore) Guardar(ctx context.Context, notif models.Notificacion, claveIdempotencia string) (models.Notificacion, error) {
	if p.pool == nil {
		return models.Notificacion{}, ErrSinConexion
	}

	id, err := aUUID(notif.ID)
	if err != nil {
		return models.Notificacion{}, err
	}

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return models.Notificacion{}, fmt.Errorf("error iniciando transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := repository.New(tx)

	_, err = q.InsertarNotificacion(ctx, repository.InsertarNotificacionParams{
		ID:                id,
		ClaveIdempotencia: aTexto(claveIdempotencia),
		Destinatario:      notif.Destinatario,
		Asunto:            notif.Asunto,
		Cuerpo:            notif.Cuerpo,
		Estado:            notif.Estado,
		ErrorDetalle:      "",
		FechaCreacion:     notif.FechaCreacion,
	})

	if errors.Is(err, pgx.ErrNoRows) && claveIdempotencia != "" {
		// Otro proceso ya insertó esta clave: se devuelve el registro existente sin auditar de nuevo
		_ = tx.Rollback(ctx)
		existente, encontrado, errLookup := p.ObtenerPorClaveIdempotencia(ctx, claveIdempotencia)
		if errLookup != nil {
			return models.Notificacion{}, errLookup
		}
		if encontrado {
			return existente, nil
		}
		return models.Notificacion{}, fmt.Errorf("conflicto de idempotencia sin registro existente")
	}
	if err != nil {
		return models.Notificacion{}, fmt.Errorf("error guardando notificación: %w", err)
	}

	err = q.InsertarAuditoria(ctx, repository.InsertarAuditoriaParams{
		NotificacionID: id,
		Accion:         accionCrear,
		Actor:          actorPorDefecto,
		Detalle:        fmt.Sprintf("Notificación registrada con estado '%s' para %s", notif.Estado, notif.Destinatario),
		Fecha:          notif.FechaCreacion,
	})
	if err != nil {
		return models.Notificacion{}, fmt.Errorf("error registrando auditoría: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return models.Notificacion{}, fmt.Errorf("error confirmando transacción: %w", err)
	}

	return notif, nil
}

// ObtenerPorClaveIdempotencia busca una notificación por su clave de idempotencia,
// devolviendo un booleano que indica si se encontró
func (p *PostgresStore) ObtenerPorClaveIdempotencia(ctx context.Context, clave string) (models.Notificacion, bool, error) {
	if clave == "" || p.pool == nil {
		return models.Notificacion{}, false, nil
	}

	fila, err := repository.New(p.pool).ObtenerNotificacionPorClaveIdempotencia(ctx, aTexto(clave))
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Notificacion{}, false, nil
	}
	if err != nil {
		return models.Notificacion{}, false, fmt.Errorf("error consultando idempotencia: %w", err)
	}

	return models.Notificacion{
		ID:            fila.ID.String(),
		Destinatario:  fila.Destinatario,
		Asunto:        fila.Asunto,
		Cuerpo:        fila.Cuerpo,
		Estado:        fila.Estado,
		FechaCreacion: fila.FechaCreacion,
	}, true, nil
}

// Listar devuelve las últimas 100 notificaciones registradas, ordenadas por fecha de creación descendente
func (p *PostgresStore) Listar(ctx context.Context) ([]models.Notificacion, error) {
	if p.pool == nil {
		return nil, ErrSinConexion
	}

	filas, err := repository.New(p.pool).ListarNotificaciones(ctx, limiteListado)
	if err != nil {
		return nil, fmt.Errorf("error listando notificaciones: %w", err)
	}

	resultado := make([]models.Notificacion, 0, len(filas))
	for _, f := range filas {
		resultado = append(resultado, models.Notificacion{
			ID:            f.ID.String(),
			Destinatario:  f.Destinatario,
			Asunto:        f.Asunto,
			Cuerpo:        f.Cuerpo,
			Estado:        f.Estado,
			FechaCreacion: f.FechaCreacion,
		})
	}

	return resultado, nil
}

// aUUID convierte un identificador textual a pgtype.UUID validando su formato
func aUUID(id string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(id); err != nil {
		return pgtype.UUID{}, fmt.Errorf("identificador de notificación inválido: %w", err)
	}
	return u, nil
}

// aTexto convierte una cadena a pgtype.Text, tratando la cadena vacía como NULL
func aTexto(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}
