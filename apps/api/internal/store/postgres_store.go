package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"notificaciones/models"
)

// PostgresStore persiste notificaciones y auditoría en PostgreSQL
type PostgresStore struct {
	db *sql.DB
}

// NuevoPostgresStore crea una instancia del repositorio PostgreSQL
func NuevoPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

// Guardar persiste una notificación en la base de datos, evitando duplicados por clave de idempotencia
func (p *PostgresStore) Guardar(ctx context.Context, notif models.Notificacion, claveIdempotencia string) (models.Notificacion, error) {
	if p.db == nil {
		return models.Notificacion{}, errors.New("conexión a base de datos no inicializada")
	}

	// Iniciar transacción para garantizar atomicidad de inserción y auditoría
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Notificacion{}, fmt.Errorf("error iniciando transacción: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Preparar valor de clave de idempotencia para inserción
	var claveSQL sql.NullString
	if claveIdempotencia != "" {
		claveSQL = sql.NullString{String: claveIdempotencia, Valid: true}
	}

	// Insertar notificación con manejo de conflicto por clave de idempotencia
	queryInsert := `
		INSERT INTO notificaciones (id, idempotency_key, destinatario, asunto, cuerpo, estado, fecha_creacion)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id;
	`

	// Ejecutar inserción y obtener ID generado
	var idInsertado string
	err = tx.QueryRowContext(
		ctx,
		queryInsert,
		notif.ID,
		claveSQL,
		notif.Destinatario,
		notif.Asunto,
		notif.Cuerpo,
		notif.Estado,
		notif.FechaCreacion,
	).Scan(&idInsertado)

	// Manejar caso de conflicto por clave de idempotencia
	if errors.Is(err, sql.ErrNoRows) && claveIdempotencia != "" {
		// Otro proceso concurrente ya insertó esta clave: devolver registro existente
		existente, encontrado, errLookup := p.ObtenerPorClaveIdempotencia(ctx, claveIdempotencia)
		if errLookup != nil {
			return models.Notificacion{}, errLookup
		}

		if encontrado {
			return existente, nil
		}
	} else if err != nil {
		return models.Notificacion{}, fmt.Errorf("error guardando notificación: %w", err)
	}

	// Actualizar ID de la notificación con el valor insertado
	queryAudit := `
		INSERT INTO auditoria_notificaciones (notificacion_id, accion, actor, detalle, fecha)
		VALUES ($1, $2, $3, $4, $5);
	`
	detalleAudit := fmt.Sprintf("Notificación registrada con estado '%s' para %s", notif.Estado, notif.Destinatario)
	if _, err := tx.ExecContext(ctx, queryAudit, notif.ID, "CREAR_NOTIFICACION", "gateway-notificaciones", detalleAudit, notif.FechaCreacion); err != nil {
		return models.Notificacion{}, fmt.Errorf("error registrando auditoría: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return models.Notificacion{}, fmt.Errorf("error confirmando transacción: %w", err)
	}

	return notif, nil
}

// ObtenerPorClaveIdempotencia busca una notificación por su clave de idempotencia, devolviendo un booleano que indica si se encontró
func (p *PostgresStore) ObtenerPorClaveIdempotencia(ctx context.Context, clave string) (models.Notificacion, bool, error) {
	if clave == "" || p.db == nil {
		return models.Notificacion{}, false, nil
	}

	// Consulta para obtener la notificación por clave de idempotencia
	query := `
		SELECT id, destinatario, asunto, cuerpo, estado, fecha_creacion
		FROM notificaciones
		WHERE idempotency_key = $1;
	`

	// Ejecutar consulta y escanear resultado
	var notif models.Notificacion
	err := p.db.QueryRowContext(ctx, query, clave).Scan(
		&notif.ID,
		&notif.Destinatario,
		&notif.Asunto,
		&notif.Cuerpo,
		&notif.Estado,
		&notif.FechaCreacion,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return models.Notificacion{}, false, nil
	}

	if err != nil {
		return models.Notificacion{}, false, fmt.Errorf("error consultando idempotencia: %w", err)
	}

	return notif, true, nil
}

// Listar devuelve las últimas 100 notificaciones registradas, ordenadas por fecha de creación descendente
func (p *PostgresStore) Listar(ctx context.Context) ([]models.Notificacion, error) {
	if p.db == nil {
		return nil, errors.New("conexión a base de datos no inicializada")
	}

	// Consulta para listar las últimas 100 notificaciones
	query := `
		SELECT id, destinatario, asunto, cuerpo, estado, fecha_creacion
		FROM notificaciones
		ORDER BY fecha_creacion DESC
		LIMIT 100;
	`

	// Ejecutar consulta y procesar resultados
	rows, err := p.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("error listando notificaciones: %w", err)
	}
	defer rows.Close()

	resultado := make([]models.Notificacion, 0)
	for rows.Next() {
		var n models.Notificacion
		if err := rows.Scan(&n.ID, &n.Destinatario, &n.Asunto, &n.Cuerpo, &n.Estado, &n.FechaCreacion); err != nil {
			return nil, fmt.Errorf("error leyendo fila de notificación: %w", err)
		}
		resultado = append(resultado, n)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterando filas de notificaciones: %w", err)
	}

	return resultado, nil
}
