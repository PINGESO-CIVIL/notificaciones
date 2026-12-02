package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"notificaciones/config"
	"notificaciones/controllers"
	"notificaciones/docs"
	"notificaciones/internal/service"
	"notificaciones/internal/store"
	"notificaciones/middleware"
)

var version = "dev"

// setupRouter configura las rutas del servidor HTTP y devuelve un http.Handler
func setupRouter() http.Handler {
	repo := store.NuevoMemoriaStore()
	servicio := service.NuevoNotificacionService(repo)
	ctrl := controllers.NuevoNotificacionController(servicio)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/notificaciones", ctrl.GetNotificaciones)
	mux.HandleFunc("POST /api/notificaciones", ctrl.CreateNotificacion)
	mux.HandleFunc("OPTIONS /api/notificaciones", ctrl.OptionsNotificaciones)
	mux.HandleFunc("GET /api/v1/notificaciones", ctrl.GetNotificaciones)
	mux.HandleFunc("POST /api/v1/notificaciones", ctrl.CreateNotificacion)
	mux.HandleFunc("OPTIONS /api/v1/notificaciones", ctrl.OptionsNotificaciones)

	// Documentación interactiva Swagger en /api/docs (deshabilitada en prod)
	docs.RegistrarRutas(mux)

	// Healthchecks según estándar
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if config.DB == nil {
			http.Error(w, "base de datos no inicializada", http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := config.DB.PingContext(ctx); err != nil {
			http.Error(w, "base de datos no disponible", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})

	return middleware.Observabilidad("notificaciones", version, mux)
}

func main() {
	config.ConnectDB()
	handler := setupRouter()

	fmt.Println("Gateway de Notificaciones corriendo en el puerto 8080")
	if err := http.ListenAndServe(":8080", handler); err != nil {
		log.Fatalf("Error al iniciar el servidor: %v", err)
	}
}
