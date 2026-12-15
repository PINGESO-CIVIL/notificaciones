package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"notificaciones/config"
	"notificaciones/controllers"
	"notificaciones/internal/mailer"
	"notificaciones/internal/service"
	"notificaciones/internal/store"
	"notificaciones/middleware"
	"notificaciones/models"
)

type reporteE2E struct {
	TotalSolicitudesConcurrentes int    `json:"total_solicitudes_concurrentes"`
	RespuestasCreated201         int    `json:"respuestas_created_201"`
	RespuestasOK200              int    `json:"respuestas_ok_200"`
	CorreosSMTPDespachados       int    `json:"correos_smtp_despachados"`
	EstadoPersistido             string `json:"estado_persistido"`
	RechazoInvalidoHTTP          int    `json:"rechazo_invalido_http"`
}

// iniciarServidorSMTPLocal inicia un servidor SMTP local que cuenta los envíos de correos.
func iniciarServidorSMTPLocal(t *testing.T) (host, port string, contador *atomic.Int32, cerrar func()) {
	// Marcar como helper para que los errores se reporten en la línea de la prueba
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("no se pudo iniciar servidor SMTP de prueba: %v", err)
	}

	// Contador de envíos de correos
	var envios atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			// Manejar la conexión SMTP en una goroutine separada
			go func(c net.Conn) {
				defer c.Close()
				lector := bufio.NewReader(c)
				_, _ = c.Write([]byte("220 localhost ESMTP\r\n"))

				// Bucle para procesar comandos SMTP
				for {
					linea, err := lector.ReadString('\n')
					if err != nil {
						return
					}

					// Procesar el comando SMTP recibido
					cmd := strings.ToUpper(strings.TrimSpace(linea))
					switch {
					// Responder a los comandos EHLO y HELO
					case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
						_, _ = c.Write([]byte("250 OK\r\n"))

					// Responder a los comandos MAIL FROM y RCPT TO
					case strings.HasPrefix(cmd, "MAIL FROM"), strings.HasPrefix(cmd, "RCPT TO"):
						_, _ = c.Write([]byte("250 OK\r\n"))

					// Procesar el comando DATA y contar el envío de correo
					case cmd == "DATA":
						_, _ = c.Write([]byte("354 End data with <CR><LF>.<CR><LF>\r\n"))
						for {
							l, err := lector.ReadString('\n')
							if err != nil || strings.TrimSpace(l) == "." {
								break
							}
						}

						envios.Add(1)
						_, _ = c.Write([]byte("250 Queued\r\n"))

					// Responder al comando QUIT y cerrar la conexión
					case cmd == "QUIT":
						_, _ = c.Write([]byte("221 Bye\r\n"))
						return

					default:
						_, _ = c.Write([]byte("250 OK\r\n"))
					}
				}
			}(conn)
		}
	}()

	// Extraer host y puerto del listener
	h, p, _ := net.SplitHostPort(ln.Addr().String())
	return h, p, &envios, func() { _ = ln.Close() }
}

// TestE2EConcurrenciaIdempotenciaYGolden realiza una prueba E2E que valida concurrencia, idempotencia y compara con un golden file
func TestE2EConcurrenciaIdempotenciaYGolden(t *testing.T) {
	// Configurar la base de datos para pruebas E2E
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("DATABASE_URL")
	}

	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5440/notificaciones_db?sslmode=disable"
	}

	t.Setenv("DATABASE_URL", dbURL)

	// Conectar a la base de datos
	config.ConnectDB()
	if config.DB == nil {
		t.Skip("PostgreSQL no disponible para E2E")
	}

	if err := config.DB.Ping(context.Background()); err != nil {
		t.Skipf("PostgreSQL no responde (%v); levanta postgres para correr E2E", err)
	}

	// Limpiar estado previo para determinismo del golden
	_, _ = config.DB.Exec(context.Background(), "TRUNCATE TABLE notificaciones, auditoria_notificaciones RESTART IDENTITY;")

	// Iniciar un servidor SMTP local para pruebas
	smtpHost, smtpPort, contadorSMTP, cerrarSMTP := iniciarServidorSMTPLocal(t)
	defer cerrarSMTP()

	t.Setenv("SMTP_HOST", smtpHost)
	t.Setenv("SMTP_PORT", smtpPort)
	t.Setenv("SMTP_USER", "")
	t.Setenv("SMTP_PASS", "")

	// Configurar repositorio, servicio y controlador
	repo := store.NuevoPostgresStore(config.DB)
	sender := mailer.NuevoSMTPSender()
	servicio := service.NuevoNotificacionService(repo, sender)
	ctrl := controllers.NuevoNotificacionController(servicio)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/notificaciones", ctrl.CreateNotificacion)
	mux.HandleFunc("GET /api/v1/notificaciones", ctrl.GetNotificaciones)
	servidorHTTP := httptest.NewServer(middleware.Observabilidad("notificaciones", "e2e", mux))
	defer servidorHTTP.Close()

	// Ejecutar solicitudes concurrentes con la misma clave de idempotencia
	const totalConcurrentes = 10
	const claveIdempotencia = "e2e-concurrente-key-001"
	payload := `{"destinatario":"agendamiento@usach.cl","asunto":"Cita confirmada","cuerpo":"Detalle de reserva"}`

	// Variables para contar respuestas y almacenar IDs recibidos
	var wg sync.WaitGroup
	var creadas201, repetidas200 atomic.Int32
	idsRecibidos := make([]string, totalConcurrentes)

	// Lanzar goroutines para solicitudes concurrentes
	for i := 0; i < totalConcurrentes; i++ {
		wg.Add(1)
		// Cada goroutine realiza una solicitud POST concurrente
		go func(idx int) {
			defer wg.Done()
			req, _ := http.NewRequest(http.MethodPost, servidorHTTP.URL+"/api/v1/notificaciones", bytes.NewBufferString(payload))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", claveIdempotencia)

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Errorf("error en petición concurrente %d: %v", idx, err)
				return
			}
			defer resp.Body.Close()

			switch resp.StatusCode {
			case http.StatusCreated:
				creadas201.Add(1)

			case http.StatusOK:
				repetidas200.Add(1)
			}

			var notif models.Notificacion
			_ = json.NewDecoder(resp.Body).Decode(&notif)
			idsRecibidos[idx] = notif.ID
		}(i)
	}
	wg.Wait()

	// Validar que todas las respuestas concurrentes devolvieron exactamente el mismo UUID
	idBase := idsRecibidos[0]
	for idx, id := range idsRecibidos {
		if id == "" || id != idBase {
			t.Fatalf("Inconsistencia de idempotencia en goroutine %d: esperaba %q, obtuve %q", idx, idBase, id)
		}
	}

	// Validar rechazo esperado (400 Bad Request)
	respBad, err := http.Post(servidorHTTP.URL+"/api/v1/notificaciones", "application/json", bytes.NewBufferString(`{"destinatario":"malo","asunto":"a","cuerpo":"b"}`))
	if err != nil {
		t.Fatalf("Error en petición inválida: %v", err)
	}
	_ = respBad.Body.Close()

	// Consultar listado real desde PostgreSQL
	respList, err := http.Get(servidorHTTP.URL + "/api/v1/notificaciones")
	if err != nil {
		t.Fatalf("Error listando notificaciones: %v", err)
	}
	defer respList.Body.Close()

	var lista []models.Notificacion
	_ = json.NewDecoder(respList.Body).Decode(&lista)
	if len(lista) != 1 {
		t.Fatalf("Se esperaba exactamente 1 fila persistida en PostgreSQL, hay %d", len(lista))
	}

	// Construir el reporte E2E actual para comparar con el golden file
	actual := reporteE2E{
		TotalSolicitudesConcurrentes: totalConcurrentes,
		RespuestasCreated201:         int(creadas201.Load()),
		RespuestasOK200:              int(repetidas200.Load()),
		CorreosSMTPDespachados:       int(contadorSMTP.Load()),
		EstadoPersistido:             lista[0].Estado,
		RechazoInvalidoHTTP:          respBad.StatusCode,
	}

	// Leer el archivo golden y deserializarlo
	goldenBytes, err := os.ReadFile(filepath.Join("testdata", "reporte_esperado.json"))
	if err != nil {
		t.Fatalf("Error al leer archivo golden: %v", err)
	}

	var esperado reporteE2E
	if err := json.Unmarshal(goldenBytes, &esperado); err != nil {
		t.Fatalf("golden JSON inválido: %v", err)
	}

	if actual != esperado {
		t.Fatalf("resultado E2E difiere del golden.\nObtenido: %+v\nEsperado: %+v", actual, esperado)
	}
}
