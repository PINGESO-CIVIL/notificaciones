package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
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

// TestObservabilidadPropagaRequestIDEnContexto verifica que el handler interno reciba el request_id
// vía RequestIDDesdeContexto, tanto si lo envía el cliente como si lo genera el middleware
func TestObservabilidadPropagaRequestIDEnContexto(t *testing.T) {
	patronUUIDv4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

	casos := []struct {
		nombre    string
		idCliente string
	}{
		{nombre: "cliente envía X-Request-Id", idCliente: "trace-grupo9-67890"},
		{nombre: "middleware genera UUID", idCliente: ""},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			var idEnContexto string
			handlerInterno := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				idEnContexto = RequestIDDesdeContexto(r.Context())
				w.WriteHeader(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodGet, "/api/v1/notificaciones", nil)
			if caso.idCliente != "" {
				req.Header.Set(headerRequestID, caso.idCliente)
			}
			rec := httptest.NewRecorder()
			Observabilidad("notificaciones", "test", handlerInterno).ServeHTTP(rec, req)

			idRespuesta := rec.Header().Get(headerRequestID)
			if idEnContexto == "" {
				t.Fatal("el handler interno no recibió request_id en el contexto")
			}
			if idEnContexto != idRespuesta {
				t.Errorf("request_id en contexto %q difiere del header de respuesta %q", idEnContexto, idRespuesta)
			}
			if caso.idCliente != "" && idEnContexto != caso.idCliente {
				t.Errorf("esperaba request_id %q en contexto, obtuve %q", caso.idCliente, idEnContexto)
			}
			if caso.idCliente == "" && !patronUUIDv4.MatchString(idEnContexto) {
				t.Errorf("esperaba un UUID v4 generado, obtuve %q", idEnContexto)
			}
		})
	}
}

// TestRequestIDDesdeContextoSinValor verifica que se devuelva cadena vacía con contexto nil o sin el valor
func TestRequestIDDesdeContextoSinValor(t *testing.T) {
	var ctxNulo context.Context
	if id := RequestIDDesdeContexto(ctxNulo); id != "" {
		t.Errorf("con contexto nil esperaba \"\", obtuve %q", id)
	}
	if id := RequestIDDesdeContexto(context.Background()); id != "" {
		t.Errorf("con contexto sin valor esperaba \"\", obtuve %q", id)
	}

	// Una clave de otro tipo con el mismo nombre no debe colisionar con la clave privada
	type claveAjena string
	ctxAjeno := context.WithValue(context.Background(), claveAjena(headerRequestID), "valor-ajeno")
	if id := RequestIDDesdeContexto(ctxAjeno); id != "" {
		t.Errorf("con clave ajena esperaba \"\", obtuve %q", id)
	}
}
