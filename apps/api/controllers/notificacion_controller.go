package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"

	"notificaciones/internal/service"
	"notificaciones/models"
)

// Constantes para los encabezados y tipos MIME
const (
	headerContentType = "Content-Type"
	mimeJSON          = "application/json"
	mimeProblemJSON   = "application/problem+json"
)

type NotificacionController struct {
	servicio service.NotificacionService
}

// NuevoNotificacionController crea un controlador con el servicio de notificaciones inyectado
func NuevoNotificacionController(servicio service.NotificacionService) *NotificacionController {
	return &NotificacionController{servicio: servicio}
}

// configurarCORS establece los encabezados CORS para permitir solicitudes desde el frontend
func configurarCORS(w http.ResponseWriter) {
	origenPermitido := os.Getenv("FRONTEND_URL")
	if origenPermitido == "" {
		origenPermitido = "http://localhost:5100"
	}

	w.Header().Set("Access-Control-Allow-Origin", origenPermitido)
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Idempotency-Key, X-Request-Id")
}

// responderProblema envía una respuesta de error en formato RFC 7807 (Problem Details)
func responderProblema(w http.ResponseWriter, r *http.Request, estado int, titulo, detalle string) {
	w.Header().Set(headerContentType, mimeProblemJSON)
	w.WriteHeader(estado)
	problema := models.ProblemaRFC9457{
		Type:     "about:blank",
		Title:    titulo,
		Status:   estado,
		Detail:   detalle,
		Instance: r.URL.Path,
	}

	_ = json.NewEncoder(w).Encode(problema)
}

// OptionsNotificaciones maneja las solicitudes OPTIONS para CORS
func (c *NotificacionController) OptionsNotificaciones(w http.ResponseWriter, _ *http.Request) {
	configurarCORS(w)
	w.WriteHeader(http.StatusOK)
}

// GetNotificaciones maneja la obtención de todas las notificaciones
func (c *NotificacionController) GetNotificaciones(w http.ResponseWriter, r *http.Request) {
	configurarCORS(w)

	lista, err := c.servicio.ListarNotificaciones(r.Context())
	if err != nil {
		responderProblema(w, r, http.StatusInternalServerError, "Error interno", "No se pudieron obtener las notificaciones.")
		return
	}

	w.Header().Set(headerContentType, mimeJSON)
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(lista)
}

// CreateNotificacion maneja la creación de una nueva notificación
func (c *NotificacionController) CreateNotificacion(w http.ResponseWriter, r *http.Request) {
	configurarCORS(w)

	// Validar que el método sea POST
	var req models.NotificacionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		responderProblema(w, r, http.StatusBadRequest, "Solicitud inválida", "El cuerpo JSON está malformado.")
		return
	}

	// Obtener la clave de idempotencia del encabezado
	claveIdempotencia := r.Header.Get("Idempotency-Key")
	notif, repetida, err := c.servicio.EnviarNotificacion(r.Context(), req, claveIdempotencia)
	if err != nil {
		if errors.Is(err, models.ErrDatosInvalidos) || errors.Is(err, models.ErrCorreoInvalido) {
			responderProblema(w, r, http.StatusBadRequest, "Datos de entrada inválidos", err.Error())
			return
		}

		if errors.Is(err, models.ErrFalloEntregaSMTP) {
			responderProblema(w, r, http.StatusBadGateway, "Error en proveedor de correo", "No fue posible entregar la notificación al servidor SMTP.")
			return
		}

		responderProblema(w, r, http.StatusInternalServerError, "Error interno", "No se pudo procesar la notificación.")
		return
	}

	// Determinar el código HTTP según si la notificación fue repetida o no
	codigoHTTP := http.StatusCreated
	if repetida {
		codigoHTTP = http.StatusOK
	}

	// Responder con la notificación creada o repetida
	w.Header().Set(headerContentType, mimeJSON)
	w.WriteHeader(codigoHTTP)
	_ = json.NewEncoder(w).Encode(notif)
}
