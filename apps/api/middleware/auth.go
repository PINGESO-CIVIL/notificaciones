package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"notificaciones/models"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

// Definición de permisos y constantes para la autenticación y autorización
const (
	PermisoNotificacionesLeer   = "notificaciones:leer"
	PermisoNotificacionesOperar = "notificaciones:operar"

	prefijoBearer     = "Bearer "
	tipoContenidoProb = "application/problem+json"
)

// ClaimsJWT representa los claims esperados en el token emitido por MS Usuarios y Roles
type ClaimsJWT struct {
	Rol         string   `json:"rol"`
	Role        string   `json:"role"`
	Roles       []string `json:"roles"`
	Permisos    []string `json:"permisos"`
	Permissions []string `json:"permissions"`
	Scope       string   `json:"scope"`
	jwt.RegisteredClaims
}

// AutenticadorJWT valida tokens JWT contra el endpoint JWKS y verifica permisos por operación
type AutenticadorJWT struct {
	jwks       keyfunc.Keyfunc
	habilitado bool
}

// NuevoAutenticadorJWT inicializa el verificador leyendo AUTH_JWKS_URL desde el entorno
func NuevoAutenticadorJWT(jwksURL string) (*AutenticadorJWT, error) {
	// Limpia el URL y valida su presencia en producción
	urlLimpia := strings.TrimSpace(jwksURL)
	if urlLimpia == "" {
		if os.Getenv("API_ENV") == "prod" {
			return nil, errors.New("AUTH_JWKS_URL es obligatorio en producción")
		}

		slog.Warn("AUTH_JWKS_URL no configurado; validación JWT deshabilitada en entorno local")
		return &AutenticadorJWT{habilitado: false}, nil
	}

	// Configura el cliente JWKS con un contexto y manejo de errores
	kf, err := keyfunc.NewDefaultCtx(context.Background(), []string{urlLimpia})
	if err != nil {
		return nil, err
	}

	// Retorna el autenticador con JWKS habilitado
	return &AutenticadorJWT{
		jwks:       kf,
		habilitado: true,
	}, nil
}

// RequerirPermiso protege un handler exigiendo un JWT válido y el permiso indicado.
func (a *AutenticadorJWT) RequerirPermiso(permiso string, siguiente http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.habilitado {
			siguiente(w, r)
			return
		}

		// Extrae el token del encabezado Authorization o de cookies de sesión
		tokenCrudo := extraerToken(r)
		if tokenCrudo == "" {
			responderErrorAuth(w, r, http.StatusUnauthorized, "No autenticado", "Se requiere un token Bearer o cookie de sesión válida.")
			return
		}

		// Parsea y valida el token JWT usando los claims definidos
		claims := &ClaimsJWT{}
		token, err := jwt.ParseWithClaims(
			tokenCrudo,
			claims,
			a.jwks.Keyfunc,
			jwt.WithValidMethods([]string{"RS256", "RS384", "RS512", "EdDSA"}),
			jwt.WithLeeway(5*time.Second),
		)

		// Maneja errores de parsing y validación del token
		if err != nil || !token.Valid {
			responderErrorAuth(w, r, http.StatusUnauthorized, "Token inválido", "El token proporcionado es inválido o ha expirado.")
			return
		}

		if !tienePermiso(claims, permiso) {
			responderErrorAuth(w, r, http.StatusForbidden, "Sin permisos", "El rol o token no cuenta con el permiso "+permiso+".")
			return
		}

		siguiente(w, r)
	}
}

// extraerToken obtiene el token JWT desde el encabezado Authorization o cookies de sesión
func extraerToken(r *http.Request) string {
	// Primero intenta obtener el token del encabezado Authorization
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(authHeader, prefijoBearer) {
		return strings.TrimSpace(strings.TrimPrefix(authHeader, prefijoBearer))
	}

	// Luego intenta obtener el token desde cookies de sesión conocidas
	for _, nombreCookie := range []string{"session", "access_token"} {
		if cookie, err := r.Cookie(nombreCookie); err == nil && strings.TrimSpace(cookie.Value) != "" {
			return strings.TrimSpace(cookie.Value)
		}
	}

	return ""
}

// tienePermiso verifica si los claims del token incluyen el permiso requerido
func tienePermiso(claims *ClaimsJWT, requerido string) bool {
	permisos := obtenerPermisosEfectivos(claims)
	return slices.Contains(permisos, requerido)
}

// obtenerPermisosEfectivos combina roles y permisos de los claims para determinar los permisos efectivos del usuario
func obtenerPermisosEfectivos(claims *ClaimsJWT) []string {
	// Combina permisos explícitos y roles para determinar los permisos efectivos
	var efectivos []string
	efectivos = append(efectivos, claims.Permisos...)
	efectivos = append(efectivos, claims.Permissions...)

	if claims.Scope != "" {
		efectivos = append(efectivos, strings.Fields(claims.Scope)...)
	}

	var roles []string
	if claims.Rol != "" {
		roles = append(roles, claims.Rol)
	}

	if claims.Role != "" {
		roles = append(roles, claims.Role)
	}

	roles = append(roles, claims.Roles...)

	// Mapea roles a permisos efectivos según reglas de negocio
	for _, rol := range roles {
		switch strings.ToLower(strings.TrimSpace(rol)) {
		case "admin", "administrador", "operador", "servicio":
			efectivos = append(efectivos, PermisoNotificacionesLeer, PermisoNotificacionesOperar)

		case "lector", "usuario":
			efectivos = append(efectivos, PermisoNotificacionesLeer)
		}
	}

	return efectivos
}

// responderErrorAuth envía una respuesta de error estandarizada en formato RFC 7807 para problemas de autenticación y autorización
func responderErrorAuth(w http.ResponseWriter, r *http.Request, estado int, titulo, detalle string) {
	// Configura CORS para permitir solicitudes desde el frontend
	origen := os.Getenv("FRONTEND_URL")
	if origen == "" {
		origen = "http://localhost:5100"
	}

	w.Header().Set("Access-Control-Allow-Origin", origen)
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Set("Content-Type", tipoContenidoProb)
	w.WriteHeader(estado)

	// Envía la respuesta en formato JSON siguiendo el estándar RFC 7807
	_ = json.NewEncoder(w).Encode(models.ProblemaRFC9457{
		Type:     "about:blank",
		Title:    titulo,
		Status:   estado,
		Detail:   detalle,
		Instance: r.URL.Path,
	})
}
