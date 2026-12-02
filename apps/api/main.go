package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"notificaciones/config"
	"notificaciones/controllers"
	"notificaciones/internal/service"
	"notificaciones/internal/store"
)

// setupRouter configura las rutas del servidor HTTP y devuelve un *http.ServeMux.
func setupRouter() *http.ServeMux {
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

	// Healthchecks según estándar de la asignatura
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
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
	return mux
}

func main() {
	config.ConnectDB()
	mux := setupRouter()

	fmt.Println("Gateway de Notificaciones corriendo en el puerto 8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatalf("Error al iniciar el servidor: %v", err)
	}
}
