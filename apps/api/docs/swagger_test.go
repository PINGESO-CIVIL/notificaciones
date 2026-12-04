package docs

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	rutaDocs    = "/api/docs"
	rutaOpenAPI = "/api/openapi.yaml"
)

// TestSwaggerHabilitadoEnDev verifica que las rutas de Swagger estén habilitadas en ambiente de desarrollo
func TestSwaggerHabilitadoEnDev(t *testing.T) {
	t.Setenv("API_ENV", "dev")
	mux := http.NewServeMux()
	RegistrarRutas(mux)

	// Verificar /api/docs
	reqDocs := httptest.NewRequest(http.MethodGet, rutaDocs, nil)
	recDocs := httptest.NewRecorder()
	mux.ServeHTTP(recDocs, reqDocs)

	if recDocs.Code != http.StatusOK {
		t.Fatalf("esperaba 200 OK en %s, obtuve %d", rutaDocs, recDocs.Code)
	}
	if !strings.Contains(recDocs.Body.String(), "SwaggerUIBundle") {
		t.Error("la respuesta HTML de /api/docs no contiene SwaggerUIBundle")
	}

	// Verificar /api/openapi.yaml
	reqSpec := httptest.NewRequest(http.MethodGet, rutaOpenAPI, nil)
	recSpec := httptest.NewRecorder()
	mux.ServeHTTP(recSpec, reqSpec)

	if recSpec.Code != http.StatusOK {
		t.Fatalf("esperaba 200 OK en %s, obtuve %d", rutaOpenAPI, recSpec.Code)
	}
	if !strings.Contains(recSpec.Body.String(), "openapi: 3.1.0") {
		t.Error("el contrato devuelto no corresponde a OpenAPI 3.1.0")
	}
}

// TestSwaggerDeshabilitadoFueraDeDev verifica que las rutas de Swagger respondan 404
// cuando API_ENV no es "dev" (producción, vacío u otro valor)
func TestSwaggerDeshabilitadoFueraDeDev(t *testing.T) {
	casos := []struct {
		nombre  string
		entorno string
	}{
		{nombre: "API_ENV=prod", entorno: "prod"},
		{nombre: "API_ENV vacío", entorno: ""},
		{nombre: "API_ENV=staging", entorno: "staging"},
	}

	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			t.Setenv("API_ENV", caso.entorno)
			mux := http.NewServeMux()
			RegistrarRutas(mux)

			for _, ruta := range []string{rutaDocs, rutaOpenAPI} {
				req := httptest.NewRequest(http.MethodGet, ruta, nil)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)

				if rec.Code != http.StatusNotFound {
					t.Errorf("con %s esperaba 404 para %s, obtuve %d", caso.nombre, ruta, rec.Code)
				}
			}
		})
	}
}

// TestSincronizacionContratoRaiz verifica que el contrato embebido en apps/api/docs/openapi.yaml esté sincronizado con contracts/openapi.yaml
func TestSincronizacionContratoRaiz(t *testing.T) {
	rutaRaiz := filepath.Join("..", "..", "..", "contracts", "openapi.yaml")
	contenidoRaiz, err := os.ReadFile(rutaRaiz)
	if err != nil {
		t.Skip("contracts/openapi.yaml no accesible desde el entorno de ejecución")
	}

	normalizadoRaiz := bytes.ReplaceAll(contenidoRaiz, []byte("\r\n"), []byte("\n"))
	normalizadoEmbebido := bytes.ReplaceAll(especificacionOpenAPI, []byte("\r\n"), []byte("\n"))

	if !bytes.Equal(normalizadoRaiz, normalizadoEmbebido) {
		t.Error("apps/api/docs/openapi.yaml está desincronizado respecto a contracts/openapi.yaml")
	}
}
