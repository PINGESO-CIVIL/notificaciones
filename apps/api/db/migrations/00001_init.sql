-- +goose Up
-- +goose StatementBegin
CREATE TABLE notificaciones (
    id                 UUID         PRIMARY KEY,
    clave_idempotencia VARCHAR(255) UNIQUE,
    destinatario       VARCHAR(255) NOT NULL,
    asunto             VARCHAR(255) NOT NULL,
    cuerpo             TEXT         NOT NULL,
    estado             VARCHAR(20)  NOT NULL DEFAULT 'pendiente',
    error_detalle      TEXT         NOT NULL DEFAULT '',
    fecha_creacion     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT notificaciones_estado_valido CHECK (estado IN ('pendiente', 'enviado', 'fallido'))
);

CREATE INDEX notificaciones_fecha_creacion_idx ON notificaciones (fecha_creacion DESC);

-- Auditoría: quién (actor), qué (accion + detalle) y cuándo (fecha)
CREATE TABLE auditoria_notificaciones (
    id              BIGSERIAL    PRIMARY KEY,
    notificacion_id UUID         NOT NULL REFERENCES notificaciones (id) ON DELETE CASCADE,
    accion          VARCHAR(50)  NOT NULL,
    actor           VARCHAR(100) NOT NULL,
    detalle         TEXT         NOT NULL,
    fecha           TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX auditoria_notificaciones_notificacion_id_idx ON auditoria_notificaciones (notificacion_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS auditoria_notificaciones;
DROP TABLE IF EXISTS notificaciones;
-- +goose StatementEnd
