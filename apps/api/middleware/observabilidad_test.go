package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestObservabilidadGeneraYPropagaRequestID verifica que el middleware Observabilidad genere un X-Request-Id si no está presente y lo propague si ya existe
func TestObservabilidadGeneraYPropagaRequestID(t *testing.T) {
	handlerBase := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})

	envuelto := Observabilidad("notificaciones", "test", handlerBase)

	// Caso 1: Sin cabecera X-Request-Id -> el middleware la genera
	reqSinID := httptest.NewRequest(http.MethodPost, "/api/v1/notificaciones", nil)
	recSinID := httptest.NewRecorder()
	envuelto.ServeHTTP(recSinID, reqSinID)

	if recSinID.Code != http.StatusCreated {
		t.Fatalf("esperaba 201 Created, obtuve %d", recSinID.Code)
	}
	if recSinID.Header().Get(headerRequestID) == "" {
		t.Error("se esperaba que el middleware generara X-Request-Id en la respuesta")
	}

	// Caso 2: Con cabecera X-Request-Id -> el middleware conserva el mismo valor
	const idExterno = "trace-grupo9-12345"
	reqConID := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	reqConID.Header.Set(headerRequestID, idExterno)
	recConID := httptest.NewRecorder()
	envuelto.ServeHTTP(recConID, reqConID)

	if recConID.Header().Get(headerRequestID) != idExterno {
		t.Errorf("esperaba X-Request-Id %q, obtuve %q", idExterno, recConID.Header().Get(headerRequestID))
	}
}
