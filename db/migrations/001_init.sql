CREATE TABLE IF NOT EXISTS notificaciones (
    id VARCHAR(36) PRIMARY KEY,
    idempotency_key VARCHAR(255) UNIQUE,
    destinatario VARCHAR(255) NOT NULL,
    asunto VARCHAR(255) NOT NULL,
    cuerpo TEXT NOT NULL,
    estado VARCHAR(50) NOT NULL DEFAULT 'pendiente',
    error_detalle TEXT NOT NULL DEFAULT '',
    fecha_creacion TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS auditoria_notificaciones (
    id BIGSERIAL PRIMARY KEY,
    notificacion_id VARCHAR(36) NOT NULL,
    accion VARCHAR(50) NOT NULL,
    actor VARCHAR(100) NOT NULL,
    detalle TEXT NOT NULL,
    fecha TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);