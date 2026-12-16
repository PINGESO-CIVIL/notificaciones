# Modos de Falla y Resiliencia — Gateway de Notificaciones (Grupo 10)

Este documento describe los modos de falla identificados para el servicio **Gateway de Notificaciones**, las medidas implementadas en arquitectura y código para prevenirlos o mitigarlos, y los mecanismos automatizados de verificación.

---

## 1. Solicitudes con datos malformados o inválidos
* **Falla posible:** Un servicio consumidor (ej. Motor de Agendamiento) envía un cuerpo JSON sintácticamente inválido, campos obligatorios vacíos (`destinatario`, `asunto`, `cuerpo`) o una dirección de correo electrónico con formato incorrecto.
* **Qué la impide:**
  * Validación estricta en `NotificacionController` al decodificar el JSON y validación de dominio en `NotificacionServiceImpl` mediante `net/mail.ParseAddress`.
  * Respuestas estandarizadas bajo **RFC 9457** (`application/problem+json`) con código HTTP `400 Bad Request`, sin exponer trazas internas ni detalles de implementación.
* **Cómo se verifica:**
  * Pruebas unitarias en `apps/api/controllers/notificacion_controller_test.go` (`TestCreateNotificacionValidaciones`) y `apps/api/internal/service/notificacion_service_test.go`.
  * Caso de rechazo validado dentro de la prueba E2E `apps/api/e2e/notificaciones_e2e_test.go` (`rechazo_invalido_http: 400`).

---

## 2. Reintentos duplicados y condiciones de carrera (Idempotencia)
* **Falla posible:** Ante latencia de red o timeouts en el cliente, un consumidor reintenta múltiples veces la misma petición `POST /api/v1/notificaciones` (incluso de forma concurrente), provocando el envío duplicado de correos al usuario final.
* **Qué la impide:**
  * Soporte obligatorio de la cabecera `Idempotency-Key`.
  * **Nivel de aplicación:** Exclusión mutua por clave (`bloqueosKey` en `NotificacionServiceImpl`) que serializa peticiones concurrentes con la misma `Idempotency-Key` antes de invocar al servidor SMTP.
  * **Nivel de base de datos:** Restricción `UNIQUE` en la columna `clave_idempotencia` de la tabla `notificaciones` (migración Goose `apps/api/db/migrations/00001_init.sql`) y manejo atómico `ON CONFLICT (clave_idempotencia) DO NOTHING` en la consulta sqlc `InsertarNotificacion` usada por `PostgresStore`.
  * Ante un reintento válido, el servicio retorna el registro original con código `200 OK` sin volver a despachar el correo.
* **Cómo se verifica:**
  * Prueba E2E de concurrencia `TestE2EConcurrenciaIdempotenciaYGolden` (`apps/api/e2e/notificaciones_e2e_test.go`), que dispara 10 solicitudes simultáneas con la misma clave y comprueba contra `apps/api/e2e/testdata/reporte_esperado.json` que se despacha exactamente 1 correo SMTP (`201 Created`) y las 9 restantes reciben `200 OK` con el mismo UUID.

---

## 3. Indisponibilidad o pérdida de conexión con PostgreSQL
* **Falla posible:** El contenedor o instancia de PostgreSQL está detenido, saturado o pierde conectividad durante el arranque o en tiempo de ejecución.
* **Qué la impide:**
  * Pool `pgxpool` configurado con límites explícitos (`MaxConns=25`, `MaxConnLifetime=5m`) y `Ping` con timeout de 5 segundos en `apps/api/config/db.go`. La API no crea ni altera tablas al arrancar: el esquema lo aplica el servicio `migrate` (Goose) antes de `backend` (`condition: service_completed_successfully`).
  * En `docker-compose.yaml`, el servicio `backend` espera la condición `service_healthy` de `postgres` (`pg_isready`) antes de iniciar.
  * El endpoint `GET /readyz` ejecuta `Ping` con timeout de 2 segundos y responde `503 Service Unavailable` si la base de datos no contesta, permitiendo que orquestadores detecten la indisponibilidad sin afectar `GET /healthz` (`200 OK`).
  * Si ocurre un error SQL durante una operación, el controlador responde `500 Internal Server Error` en formato RFC 9457 ocultando mensajes del motor de base de datos.
* **Cómo se verifica:**
  * Pruebas `TestHealthz` y `TestReadyz` en `apps/api/main_test.go`.
  * Pruebas de manejo de conexión nula en `apps/api/internal/store/postgres_store_test.go` (`TestPostgresStoreSinConexion`).

---

## 4. Caída, rechazo o latencia excesiva del servidor SMTP
* **Falla posible:** El servidor SMTP externo (o Mailpit en desarrollo) no responde, rechaza credenciales/destinatarios o queda colgado indefinidamente bloqueando goroutines del servidor HTTP.
* **Qué la impide:**
  * Cliente `SMTPSender` (`apps/api/internal/mailer/smtp_sender.go`) configurado con `net.Dialer{Timeout: 5 * time.Second}` y `conn.SetDeadline` explícito de 5 segundos por operación.
  * Si el envío SMTP falla, la notificación se persiste igualmente en PostgreSQL con `estado = "fallido"` junto con su registro en la tabla `auditoria_notificaciones` para trazabilidad.
  * El controlador traduce `models.ErrFalloEntregaSMTP` a una respuesta `502 Bad Gateway` (`application/problem+json`) sin filtrar direcciones IP ni credenciales SMTP.
* **Cómo se verifica:**
  * Pruebas unitarias con servidor TCP simulado y cierre forzado de conexión en `apps/api/internal/mailer/smtp_sender_test.go` (`TestEnviarCorreoExitoYError`).
  * Simulación de fallo de envío en `apps/api/internal/service/notificacion_service_test.go` verificando el retorno de `ErrFalloEntregaSMTP`.

---

## 5. Inconsistencia de datos entre notificación y auditoría
* **Falla posible:** Se registra una notificación en la tabla `notificaciones`, pero falla el registro de auditoría (o viceversa), dejando operaciones sin trazabilidad de quién, qué y cuándo.
* **Qué la impide:**
  * Uso de transacciones ACID explícitas (`db.BeginTx`, `tx.Commit`, `defer tx.Rollback()`) en `PostgresStore.Guardar` (`apps/api/internal/store/postgres_store.go`), garantizando que la inserción en `notificaciones` y en `auditoria_notificaciones` se confirmen o reviertan de forma atómica.
* **Cómo se verifica:**
  * Pruebas de persistencia contra PostgreSQL real en `apps/api/internal/store/postgres_store_test.go` y `apps/api/e2e/notificaciones_e2e_test.go`.

---

## 6. Fuga de información sensible en logs o repositorio
* **Falla posible:** Exposición de credenciales SMTP, cadenas de conexión a PostgreSQL o cuerpos completos de mensajes privados en logs de aplicación o en el historial de Git.
* **Qué la impide:**
  * Middleware `Observabilidad` (`apps/api/middleware/observabilidad.go`) basado en `log/slog` con salida JSON estructurada que registra únicamente metadatos operativos (`servicio`, `version`, `request_id`, `metodo`, `ruta`, `estado`, `duracion_ms`), omitiendo cabeceras sensibles y payloads.
  * Endpoint `/api/docs` y `/api/openapi.yaml` deshabilitados automáticamente cuando `API_ENV=prod`.
  * Escaneo automático en CI con **Gitleaks**, **Trivy** y **SonarQube** sobre cada Push y Pull Request.
* **Cómo se verifica:**
  * Pruebas unitarias en `apps/api/middleware/observabilidad_test.go` y `apps/api/docs/swagger_test.go` (`TestSwaggerDeshabilitadoEnProd`).
  * Job `seguridad` en `.github/workflows/ci.yml` (0 hallazgos permitidos en Gitleaks y Trivy HIGH/CRITICAL).

---

## 7. Desviación o ruptura del contrato OpenAPI con consumidores
* **Falla posible:** Cambios en rutas, esquemas JSON o códigos de estado del backend rompen la integración con el frontend o con otros microservicios del curso.
* **Qué la impide:**
  * Contrato único en `contracts/openapi.yaml` (OpenAPI 3.1.0) incrustado en el binario mediante `//go:embed` en `apps/api/docs/swagger.go`.
* **Cómo se verifica:**
  * Prueba unitaria `TestSincronizacionContratoRaiz` (`apps/api/docs/swagger_test.go`) que compara byte a byte el contrato embebido en la API con `contracts/openapi.yaml`.
  * Validación de compatibilidad con `oasdiff` contra `main` y la release `hito-1`.
