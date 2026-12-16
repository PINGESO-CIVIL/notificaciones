package controllers

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"notificaciones/internal/service"
	"notificaciones/models"
)

const rutaNotificacionesV1 = "/api/v1/notificaciones"

type stubMailer struct{}

func (s *stubMailer) EnviarCorreo(_ context.Context, _, _, _ string) error { return nil }

// stubStore es un doble de prueba (solo tests) que implementa store.NotificacionStore
type stubStore struct {
	mu           sync.Mutex
	filas        []models.Notificacion
	idempotencia map[string]models.Notificacion
}

func (s *stubStore) Guardar(_ context.Context, n models.Notificacion, clave string) (models.Notificacion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if clave != "" {
		if existente, ok := s.idempotencia[clave]; ok {
			return existente, nil
		}
		s.idempotencia[clave] = n
	}
	s.filas = append(s.filas, n)
	return n, nil
}

func (s *stubStore) ObtenerPorClaveIdempotencia(_ context.Context, clave string) (models.Notificacion, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.idempotencia[clave]
	return n, ok, nil
}

func (s *stubStore) Listar(_ context.Context) ([]models.Notificacion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]models.Notificacion(nil), s.filas...), nil
}

// nuevoControladorPrueba crea un controlador de notificaciones para pruebas con dobles de repositorio y mailer
func nuevoControladorPrueba() *NotificacionController {
	repo := &stubStore{idempotencia: make(map[string]models.Notificacion)}
	servicio := service.NuevoNotificacionService(repo, &stubMailer{})
	return NuevoNotificacionController(servicio)
}

// TestOptionsNotificaciones verifica que la respuesta OPTIONS sea correcta
func TestOptionsNotificaciones(t *testing.T) {
	ctrl := nuevoControladorPrueba()
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/notificaciones", nil)
	rec := httptest.NewRecorder()

	ctrl.OptionsNotificaciones(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperaba 200 OK en OPTIONS, obtuve %d", rec.Code)
	}

	if rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("esperaba Access-Control-Allow-Credentials=true, obtuve %q", rec.Header().Get("Access-Control-Allow-Credentials"))
	}
}

// TestCreateNotificacionValidaciones verifica que la creación de notificaciones maneje correctamente los errores de validación
func TestCreateNotificacionValidaciones(t *testing.T) {
	ctrl := nuevoControladorPrueba()
	casos := []struct {
		nombre string
		body   string
	}{
		{"JSON malformado", `{invalido}`},
		{"Campos vacíos", `{"destinatario":"","asunto":"","cuerpo":""}`},
		{"Correo inválido", `{"destinatario":"no-es-correo","asunto":"Hola","cuerpo":"Mensaje"}`},
	}

	// Ejecutar cada caso de prueba
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, rutaNotificacionesV1, bytes.NewBufferString(tc.body))
			rec := httptest.NewRecorder()

			ctrl.CreateNotificacion(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("caso %s: esperaba 400 Bad Request, obtuve %d", tc.nombre, rec.Code)
			}
		})
	}
}

// TestFlujoCompletoEIdempotenciaHTTP verifica que el flujo completo de creación y recuperación de notificaciones funcione correctamente y que la idempotencia se mantenga
func TestFlujoCompletoEIdempotenciaHTTP(t *testing.T) {
	ctrl := nuevoControladorPrueba()
	payload := `{"destinatario":"cliente@usach.cl","asunto":"Aviso de prueba","cuerpo":"Contenido de prueba"}`

	// Primer POST -> 201 Created
	req1 := httptest.NewRequest(http.MethodPost, rutaNotificacionesV1, bytes.NewBufferString(payload))
	req1.Header.Set("Idempotency-Key", "http-idem-001")
	rec1 := httptest.NewRecorder()
	ctrl.CreateNotificacion(rec1, req1)

	if rec1.Code != http.StatusCreated {
		t.Fatalf("esperaba 201 Created, obtuve %d", rec1.Code)
	}

	// Segundo POST con misma clave -> 200 OK
	req2 := httptest.NewRequest(http.MethodPost, rutaNotificacionesV1, bytes.NewBufferString(payload))
	req2.Header.Set("Idempotency-Key", "http-idem-001")
	rec2 := httptest.NewRecorder()
	ctrl.CreateNotificacion(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("esperaba 200 OK en reintento idempotente, obtuve %d", rec2.Code)
	}

	// GET historial -> 200 OK
	reqGet := httptest.NewRequest(http.MethodGet, rutaNotificacionesV1, nil)
	recGet := httptest.NewRecorder()
	ctrl.GetNotificaciones(recGet, reqGet)

	if recGet.Code != http.StatusOK {
		t.Fatalf("esperaba 200 OK en GET, obtuve %d", recGet.Code)
	}
}
