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
	// Inicializa el repositorio, el servicio y el controlador de notificaciones
	repo := store.NuevoPostgresStore(config.DB)
	sender := mailer.NuevoSMTPSender()
	servicio := service.NuevoNotificacionService(repo, sender)
	ctrl := controllers.NuevoNotificacionController(servicio)

	// Inicializa el autenticador JWT usando la URL del JWKS desde las variables de entorno
	auth, err := middleware.NuevoAutenticadorJWT(os.Getenv("AUTH_JWKS_URL"))
	if err != nil {
		log.Fatalf("Error inicializando autenticador JWT: %v", err)
	}

	leer := func(h http.HandlerFunc) http.HandlerFunc {
		return auth.RequerirPermiso(middleware.PermisoNotificacionesLeer, h)
	}

	operar := func(h http.HandlerFunc) http.HandlerFunc {
		return auth.RequerirPermiso(middleware.PermisoNotificacionesOperar, h)
	}

	// Configura el enrutador HTTP con las rutas y los middlewares correspondientes
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/notificaciones", leer(ctrl.GetNotificaciones))
	mux.HandleFunc("POST /api/notificaciones", operar(ctrl.CreateNotificacion))
	mux.HandleFunc("OPTIONS /api/notificaciones", ctrl.OptionsNotificaciones)
	mux.HandleFunc("GET /api/v1/notificaciones", leer(ctrl.GetNotificaciones))
	mux.HandleFunc("POST /api/v1/notificaciones", operar(ctrl.CreateNotificacion))
	mux.HandleFunc("OPTIONS /api/v1/notificaciones", ctrl.OptionsNotificaciones)

	docs.RegistrarRutas(mux)

	// Rutas de salud y readiness para monitoreo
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
		if err := config.DB.Ping(ctx); err != nil {
			http.Error(w, "Base de datos no disponible", http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})

	return middleware.Observabilidad("notificaciones", version, mux)
}

func main() {
	// Valida la configuración antes de iniciar el servidor
	if err := config.ValidarConfiguracion(); err != nil {
		log.Fatalf("Configuración inválida: %v", err)
	}

	// Conecta a la base de datos y configura el enrutador
	config.ConnectDB()
	handler := setupRouter()

	// Obtiene el puerto desde la variable de entorno o usa el valor por defecto
	puerto := os.Getenv("API_PORT")
	if puerto == "" {
		puerto = "8080"
	}

	// Inicia el servidor HTTP y escucha en el puerto especificado
	fmt.Printf("Gateway de Notificaciones corriendo en el puerto %s\n", puerto)
	if err := http.ListenAndServe(":"+puerto, handler); err != nil {
		log.Fatalf("Error al iniciar el servidor: %v", err)
	}
}
