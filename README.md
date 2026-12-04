# MS Notificaciones — Grupo 10 (DAS)

Repositorio del microservicio **MS Notificaciones** (`notificaciones`), gateway de correos y alertas desarrollado bajo los lineamientos técnicos del curso **DAS (Desarrollo de Microservicios)**.

### Enlaces de Evidencia
- **Pipeline de CI (GitHub Actions):** https://github.com/PINGESO-CIVIL/notificaciones/actions
- **Panel de SonarQube:** proyecto `notificaciones` (clave `sonar.projectKey=notificaciones`). En local: http://localhost:9000/dashboard?id=notificaciones

---

## 1. Descripción del Servicio

Servicio genérico encargado de recibir payloads de notificación (`destinatario`, `asunto`, `cuerpo`) vía API REST y despachar correos electrónicos mediante SMTP. Registra el historial de envíos y soporta idempotencia mediante el header `Idempotency-Key`.

### Dependencias

| Relación | Microservicio | Uso |
| :--- | :--- | :--- |
| **Depende de** | **MS Usuarios y Roles** | Validación de JWT con las llaves públicas publicadas en `AUTH_JWKS_URL` y referencia de usuarios. Contrato: [`contracts/externos/usuarios.yaml`](contracts/externos/usuarios.yaml) |
| **Consumido por** | **MS Agenda** | Envío de correos y alertas de reservas a través de `POST /api/v1/notificaciones` |

### Endpoints principales

| Método | Ruta | Permiso | Descripción |
| :--- | :--- | :--- | :--- |
| `GET` | `/healthz` | Público | Liveness |
| `GET` | `/readyz` | Público | Readiness (verifica PostgreSQL) |
| `GET` | `/api/v1/notificaciones` | `notificaciones:leer` | Historial de notificaciones |
| `POST` | `/api/v1/notificaciones` | `notificaciones:operar` | Envía una notificación (`201` nueva, `200` reintento idempotente) |

Los errores siguen RFC 9457 (`application/problem+json`). El contrato completo está en [`contracts/openapi.yaml`](contracts/openapi.yaml) (OpenAPI 3.1.0).

### Observabilidad
- Cada respuesta incluye `X-Request-Id` (se respeta el recibido o se genera un UUID v4) y se propaga en el contexto de la petición.
- Logs estructurados JSON (`log/slog`) hacia `stdout` con los campos `servicio`, `version`, `request_id`, `metodo`, `ruta`, `estado` y `duracion_ms`. No se registran tokens, contraseñas, cookies ni cuerpos de petición.

---

## 2. Ejecución Local

```bash
# 1. Crear el archivo de variables de entorno (en PowerShell: Copy-Item .env.example .env)
cp .env.example .env

# 2. Construir y levantar todos los servicios
docker compose up -d --build
```

| Servicio | URL / Puerto | Notas |
| :--- | :--- | :--- |
| **Frontend (Vue 3)** | http://localhost:5100 | Formulario de envío e historial de notificaciones |
| **Backend API (Go)** | http://localhost:5101 | `/healthz`, `/readyz`, `/api/v1/notificaciones` |
| **Swagger UI** | http://localhost:5101/api/docs | Disponible **solo** con `API_ENV=dev` (contrato en `/api/openapi.yaml`) |
| **Mailpit (SMTP dev)** | http://localhost:8025 (interfaz web) / puerto `1025` (SMTP) | Captura los correos enviados en desarrollo |
| **PostgreSQL 17** | `localhost:5440` | Base de datos `notificaciones_db` |

> Las credenciales locales se definen en `.env` (no versionado). Nunca subas secretos al repositorio: el hook `lefthook` y el pipeline ejecutan Gitleaks.

### Pruebas

```bash
cd apps/api && go test ./... && go vet ./...
cd apps/web && npm ci && npm run build
```

---

## 3. Estructura del Repositorio

```text
notificaciones/
├── apps/
│   ├── api/                                   # Backend en Go (módulo `notificaciones`)
│   │   ├── config/
│   │   │   ├── db.go                          # Conexión PostgreSQL (pgx/v5) y esquema
│   │   │   └── db_test.go
│   │   ├── controllers/
│   │   │   ├── notificacion_controller.go     # Handlers REST, CORS y errores RFC 9457
│   │   │   └── notificacion_controller_test.go
│   │   ├── docs/
│   │   │   ├── openapi.yaml                   # Copia embebida de contracts/openapi.yaml
│   │   │   ├── swagger.go                     # Swagger UI en /api/docs (solo API_ENV=dev)
│   │   │   └── swagger_test.go                # Incluye prueba de sincronización del contrato
│   │   ├── internal/
│   │   │   ├── service/
│   │   │   │   ├── notificacion_service.go    # Lógica de negocio, validaciones e idempotencia
│   │   │   │   └── notificacion_service_test.go
│   │   │   └── store/
│   │   │       ├── notificacion_store.go      # Persistencia (implementación en memoria)
│   │   │       └── notificacion_store_test.go
│   │   ├── middleware/
│   │   │   ├── observabilidad.go              # X-Request-Id + logs JSON con log/slog
│   │   │   └── observabilidad_test.go
│   │   ├── models/
│   │   │   ├── notificacion.go                # Structs de request/response, errores de dominio y RFC 9457
│   │   │   └── notificacion_test.go
│   │   ├── Dockerfile                         # Multi-stage (alpine:3.23, USER 10001:10001, healthcheck)
│   │   ├── go.mod / go.sum
│   │   ├── main.go                            # Enrutador HTTP y conexión de middlewares
│   │   └── main_test.go
│   └── web/                                   # Frontend SPA (Vue 3 + Vite)
│       ├── public/                            # Íconos estáticos
│       ├── src/
│       │   ├── components/
│       │   │   ├── FormularioNotificacion.vue # Formulario de envío con validación
│       │   │   └── HistorialNotificaciones.vue# Tabla de historial con recarga
│       │   ├── services/
│       │   │   └── notificacionesApi.js       # Única capa HTTP (fetch, Idempotency-Key, RFC 9457)
│       │   ├── App.vue
│       │   ├── main.js
│       │   └── style.css
│       ├── Dockerfile                         # Multi-stage (node:22-alpine + nginx-unprivileged)
│       ├── nginx.conf                         # Servidor web en puerto interno 8080
│       ├── index.html
│       ├── package.json / package-lock.json
│       └── vite.config.js
├── contracts/
│   ├── openapi.yaml                           # Contrato OpenAPI 3.1.0 propio (API-First)
│   └── externos/
│       └── usuarios.yaml                      # Contrato de referencia de MS Usuarios y Roles
├── docs/
│   └── modos-de-falla.md                      # Matriz de resiliencia y modos de falla
├── .github/
│   └── workflows/
│       └── ci.yml                             # Pipeline CI (calidad, seguridad e imagen)
├── .env.example                               # Plantilla de variables de entorno (sin secretos reales)
├── .trivyignore.yaml                          # Excepciones autorizadas de Trivy
├── docker-compose.yaml                        # PostgreSQL 17, Mailpit, API y Web
├── lefthook.yml                               # Hook pre-commit con Gitleaks
├── sonar-project.properties                   # Configuración SonarQube (projectKey=notificaciones)
└── README.md
```
