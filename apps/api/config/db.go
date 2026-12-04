package config

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var (
	DB       *sql.DB
	muSchema sync.Mutex
)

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

// ConnectDB establece la conexión con la base de datos PostgreSQL y crea la tabla de notificaciones si no existe
func ConnectDB() {
	// Obtener la URL de la base de datos desde la variable de entorno
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5440/notificaciones_db?sslmode=disable"
	}

	// Abrir la conexión a la base de datos
	var err error
	DB, err = sql.Open("pgx", databaseURL)
	if err != nil {
		log.Fatalf("Error al abrir conexión con PostgreSQL: %v", err)
	}

	// Configuración de la conexión
	DB.SetMaxOpenConns(25)
	DB.SetMaxIdleConns(5)
	DB.SetConnMaxLifetime(5 * time.Minute)

	// Verificar la conexión a la base de datos con un contexto de tiempo de espera
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Intentar hacer ping a la base de datos para verificar la conexión
	if err = DB.PingContext(ctx); err != nil {
		log.Printf("Aviso: No se pudo conectar a PostgreSQL aún (%v). Se reintentará en cada consulta.", err)
	} else {
		fmt.Println("Conectado exitosamente a PostgreSQL!")
		initSchema()
	}
}

// initSchema crea la tabla de notificaciones si no existe
func initSchema() {
	if DB == nil {
		return
	}

	muSchema.Lock()
	defer muSchema.Unlock()

	// Definir las consultas SQL para crear la tabla de notificaciones y la tabla de auditoría
	queries := []string{
		`CREATE TABLE IF NOT EXISTS notificaciones (
			id VARCHAR(36) PRIMARY KEY,
			idempotency_key VARCHAR(255) UNIQUE,
			destinatario VARCHAR(255) NOT NULL,
			asunto VARCHAR(255) NOT NULL,
			cuerpo TEXT NOT NULL,
			estado VARCHAR(50) NOT NULL DEFAULT 'pendiente',
			error_detalle TEXT NOT NULL DEFAULT '',
			fecha_creacion TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
		`ALTER TABLE notificaciones ADD COLUMN IF NOT EXISTS idempotency_key VARCHAR(255) UNIQUE;`,
		`ALTER TABLE notificaciones ADD COLUMN IF NOT EXISTS error_detalle TEXT NOT NULL DEFAULT '';`,
		`CREATE TABLE IF NOT EXISTS auditoria_notificaciones (
			id BIGSERIAL PRIMARY KEY,
			notificacion_id VARCHAR(36) NOT NULL,
			accion VARCHAR(50) NOT NULL,
			actor VARCHAR(100) NOT NULL,
			detalle TEXT NOT NULL,
			fecha TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
		);`,
	}

	// Ejecutar cada consulta de creación de tabla y manejo de errores
	for _, q := range queries {
		if _, err := DB.Exec(q); err != nil {
			log.Printf("Aviso al inicializar esquema: %v", err)
		}
	}
}
