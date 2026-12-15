package config

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DB es el pool de conexiones pgx compartido por la aplicación.
// El esquema lo administra exclusivamente Goose (servicio migrate); la API nunca migra al arrancar.
var DB *pgxpool.Pool

const databaseURLPorDefecto = "postgres://postgres:postgres@localhost:5440/notificaciones_db?sslmode=disable"

// ValidarConfiguracion verifica que las variables esenciales tengan valores válidos al iniciar
func ValidarConfiguracion() error {
	puerto := strings.TrimSpace(os.Getenv("API_PORT"))
	if puerto == "" {
		puerto = "8080"
	}

	if strings.ContainsAny(puerto, " \t\n\r") {
		return fmt.Errorf("API_PORT inválido: %q", puerto)
	}

	return nil
}

// ConnectDB crea el pool de conexiones a PostgreSQL. No crea ni modifica tablas.
func ConnectDB() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = databaseURLPorDefecto
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		log.Fatalf("DATABASE_URL inválida: %v", err)
	}

	cfg.MaxConns = 25
	cfg.MinConns = 0
	cfg.MaxConnLifetime = 5 * time.Minute

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// pgxpool.NewWithConfig no abre conexiones de inmediato; el ping valida disponibilidad
	DB, err = pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		log.Fatalf("Error al crear pool de PostgreSQL: %v", err)
	}

	if err = DB.Ping(ctx); err != nil {
		log.Printf("Aviso: No se pudo conectar a PostgreSQL aún (%v). Se reintentará en cada consulta.", err)
		return
	}

	fmt.Println("Conectado exitosamente a PostgreSQL!")
}
