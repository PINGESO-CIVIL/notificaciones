package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"notificaciones/config"
	"notificaciones/controllers"
	"notificaciones/docs"
	"notificaciones/internal/mailer"
	"notificaciones/internal/service"
	"notificaciones/internal/store"
	"notificaciones/middleware"
)

var version = "dev"

// setupRouter configura las rutas del servidor HTTP y devuelve un http.Handler
func setupRouter() http.Handler {
	// Inicializa el repositorio, el servicio y el controlador
	repo := store.NuevoPostgresStore(config.DB)
	sender := mailer.NuevoSMTPSender()
	servicio := service.NuevoNotificacionService(repo, sender)
	ctrl := controllers.NuevoNotificacionController(servicio)

	// Configura el enrutador y las rutas
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/notificaciones", ctrl.GetNotificaciones)
	mux.HandleFunc("POST /api/notificaciones", ctrl.CreateNotificacion)
	mux.HandleFunc("OPTIONS /api/notificaciones", ctrl.OptionsNotificaciones)
	mux.HandleFunc("GET /api/v1/notificaciones", ctrl.GetNotificaciones)
	mux.HandleFunc("POST /api/v1/notificaciones", ctrl.CreateNotificacion)
	mux.HandleFunc("OPTIONS /api/v1/notificaciones", ctrl.OptionsNotificaciones)

	docs.RegistrarRutas(mux)

	// Rutas de salud y readiness
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if config.DB == nil {
			http.Error(w, "Base de datos no inicializada", http.StatusServiceUnavailable)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := config.DB.PingContext(ctx); err != nil {
			http.Error(w, "Base de datos no disponible", http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})

	return middleware.Observabilidad("notificaciones", version, mux)
}

func main() {
	if err := config.ValidarConfiguracion(); err != nil {
		log.Fatalf("Configuración inválida: %v", err)
	}

	config.ConnectDB()
	handler := setupRouter()

	puerto := os.Getenv("API_PORT")
	if puerto == "" {
		puerto = "8080"
	}

	fmt.Printf("Gateway de Notificaciones corriendo en el puerto %s\n", puerto)
	if err := http.ListenAndServe(":"+puerto, handler); err != nil {
		log.Fatalf("Error al iniciar el servidor: %v", err)
	}
}
