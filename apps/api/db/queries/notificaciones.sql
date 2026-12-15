-- name: InsertarNotificacion :one
-- Inserta una notificación; si la clave de idempotencia ya existe no inserta y no retorna filas.
INSERT INTO notificaciones (id, clave_idempotencia, destinatario, asunto, cuerpo, estado, error_detalle, fecha_creacion)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (clave_idempotencia) DO NOTHING
RETURNING id;

-- name: ObtenerNotificacionPorClaveIdempotencia :one
SELECT id, destinatario, asunto, cuerpo, estado, fecha_creacion
FROM notificaciones
WHERE clave_idempotencia = $1;

-- name: ActualizarEstadoNotificacion :exec
UPDATE notificaciones
SET estado = $2, error_detalle = $3
WHERE id = $1;

-- name: ListarNotificaciones :many
SELECT id, destinatario, asunto, cuerpo, estado, fecha_creacion
FROM notificaciones
ORDER BY fecha_creacion DESC
LIMIT $1;

-- name: InsertarAuditoria :exec
INSERT INTO auditoria_notificaciones (notificacion_id, accion, actor, detalle, fecha)
VALUES ($1, $2, $3, $4, $5);
