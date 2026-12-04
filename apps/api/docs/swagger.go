package docs

import (
	_ "embed"
	"net/http"
	"os"
	"strings"
)

//go:embed openapi.yaml
var especificacionOpenAPI []byte

const htmlSwaggerUI = `<!DOCTYPE html>
<html lang="es">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Swagger UI - Gateway de Notificaciones (Grupo 10)</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = function () {
      window.ui = SwaggerUIBundle({
        url: '/api/openapi.yaml',
        dom_id: '#swagger-ui',
        presets: [SwaggerUIBundle.presets.apis, SwaggerUIBundle.SwaggerUIStandalonePreset],
        layout: 'BaseLayout'
      });
    };
  </script>
</body>
</html>`

// entornoDesarrollo es el único valor de API_ENV que habilita la documentación interactiva
const entornoDesarrollo = "dev"

// RegistrarRutas habilita /api/docs y /api/openapi.yaml únicamente cuando API_ENV=dev.
// Con API_ENV vacío, "prod" o cualquier otro valor las rutas no se registran (responden 404)
func RegistrarRutas(mux *http.ServeMux) {
	entorno := strings.ToLower(strings.TrimSpace(os.Getenv("API_ENV")))
	if entorno != entornoDesarrollo {
		return
	}

	mux.HandleFunc("GET /api/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(especificacionOpenAPI)
	})

	mux.HandleFunc("GET /api/docs", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(htmlSwaggerUI))
	})
}
