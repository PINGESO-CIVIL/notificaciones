package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestHealthz verifica que la ruta /healthz devuelva 200 OK y el cuerpo "ok"
func TestHealthz(t *testing.T) {
	handler := setupRouter()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperaba status 200 para /healthz, obtuve %d", rec.Code)
	}

	body, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatalf("error leyendo body: %v", err)
	}

	if string(body) != "ok" {
		t.Errorf("esperaba 'ok', obtuve '%s'", string(body))
	}

	if rec.Header().Get("X-Request-Id") == "" {
		t.Error("se esperaba cabecera X-Request-Id en /healthz")
	}
}

// TestReadyz verifica que la ruta /readyz devuelva 200 OK si la base de datos está disponible, o 503 si no lo está
func TestReadyz(t *testing.T) {
	handler := setupRouter()
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK && rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperaba status 200 o 503 para /readyz, obtuve %d", rec.Code)
	}
}

// TestRouterRoutesYDocs verifica que las rutas principales y la documentación Swagger estén disponibles
func TestRouterRoutesYDocs(t *testing.T) {
	t.Setenv("API_ENV", "dev")
	handler := setupRouter()

	for _, path := range []string{"/api/notificaciones", "/api/v1/notificaciones"} {
		req := httptest.NewRequest(http.MethodOptions, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("esperaba status 200 para OPTIONS %s, obtuve %d", path, rec.Code)
		}
	}

	reqDocs := httptest.NewRequest(http.MethodGet, "/api/docs", nil)
	recDocs := httptest.NewRecorder()
	handler.ServeHTTP(recDocs, reqDocs)
	if recDocs.Code != http.StatusOK {
		t.Errorf("esperaba status 200 para GET /api/docs, obtuve %d", recDocs.Code)
	}
}
