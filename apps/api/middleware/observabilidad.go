package middleware

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

const headerRequestID = "X-Request-Id"

// ctxKeyRequestID es la clave tipada y privada para guardar el request_id en el contexto,
// evitando colisiones con claves de otros paquetes
type ctxKeyRequestID struct{}

// RequestIDDesdeContexto devuelve el request_id guardado por el middleware Observabilidad,
// o una cadena vacía si el contexto es nil o no contiene el valor
func RequestIDDesdeContexto(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if reqID, ok := ctx.Value(ctxKeyRequestID{}).(string); ok {
		return reqID
	}
	return ""
}

// registradorRespuesta es un envoltorio de http.ResponseWriter que registra el código de estado HTTP
type registradorRespuesta struct {
	http.ResponseWriter
	codigo int
}

// WriteHeader registra el código de estado HTTP y llama al método WriteHeader del ResponseWriter subyacente
func (r *registradorRespuesta) WriteHeader(codigo int) {
	r.codigo = codigo
	r.ResponseWriter.WriteHeader(codigo)
}

// generarRequestID genera un identificador único para la solicitud en formato UUID
func generarRequestID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Observabilidad envuelve un http.Handler para gestionar X-Request-Id y emitir logs JSON con log/slog
func Observabilidad(servicio, version string, siguiente http.Handler) http.Handler {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()

		reqID := strings.TrimSpace(r.Header.Get(headerRequestID))
		if reqID == "" {
			reqID = generarRequestID()
			r.Header.Set(headerRequestID, reqID)
		}
		w.Header().Set(headerRequestID, reqID)

		// Propagar el request_id por contexto para capas internas (servicios, clientes HTTP salientes)
		r = r.WithContext(context.WithValue(r.Context(), ctxKeyRequestID{}, reqID))

		rec := &registradorRespuesta{
			ResponseWriter: w,
			codigo:         http.StatusOK,
		}

		siguiente.ServeHTTP(rec, r)

		duracionMs := time.Since(inicio).Milliseconds()
		logger.Info("peticion_http",
			slog.String("servicio", servicio),
			slog.String("version", version),
			slog.String("request_id", reqID),
			slog.String("metodo", r.Method),
			slog.String("ruta", r.URL.Path),
			slog.Int("estado", rec.codigo),
			slog.Int64("duracion_ms", duracionMs),
		)
	})
}
