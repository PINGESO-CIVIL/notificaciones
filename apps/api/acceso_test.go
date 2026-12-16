package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"notificaciones/config"
	"notificaciones/middleware"

	"github.com/golang-jwt/jwt/v5"
)

// Constantes para pruebas de autenticación JWT
const (
	kidPrueba            = "clave-prueba-hito2"
	rutaNotificacionesV1 = "/api/v1/notificaciones"
)

// iniciarServidorJWKS inicia un servidor HTTP de prueba que sirve un JWKS con la clave pública proporcionada
func iniciarServidorJWKS(t *testing.T, pub *rsa.PublicKey) *httptest.Server {
	// Marca la función como un helper para que los errores se reporten en la línea de llamada
	t.Helper()
	jwks := map[string]any{
		"keys": []map[string]any{
			{
				"kty": "RSA",
				"alg": "RS256",
				"use": "sig",
				"kid": kidPrueba,
				"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
			},
		},
	}

	// Crea un servidor HTTP de prueba que responde con el JWKS en formato JSON
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))

	t.Cleanup(srv.Close)
	return srv
}

// firmarTokenPrueba genera un JWT firmado con la clave privada proporcionada y los claims especificados
func firmarTokenPrueba(t *testing.T, priv *rsa.PrivateKey, claims middleware.ClaimsJWT) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kidPrueba
	firmado, err := token.SignedString(priv)
	if err != nil {
		t.Fatalf("error firmando JWT de prueba: %v", err)
	}

	return firmado
}

// TestMatrizAccesoPorRol prueba la matriz de acceso por rol y permisos utilizando JWTs firmados
func TestMatrizAccesoPorRol(t *testing.T) {
	// Genera una llave RSA para firmar los JWTs de prueba e inicia un servidor JWKS que sirve la clave pública correspondiente
	llavePrivada, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("error generando llave RSA: %v", err)
	}

	srvJWKS := iniciarServidorJWKS(t, &llavePrivada.PublicKey)

	// Crea un autenticador JWT utilizando la URL del servidor JWKS de prueba
	auth, err := middleware.NuevoAutenticadorJWT(srvJWKS.URL)
	if err != nil {
		t.Fatalf("error creando autenticador: %v", err)
	}

	// Configura un router HTTP de prueba con rutas protegidas por permisos
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("GET "+rutaNotificacionesV1, auth.RequerirPermiso(middleware.PermisoNotificacionesLeer, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	mux.HandleFunc("POST "+rutaNotificacionesV1, auth.RequerirPermiso(middleware.PermisoNotificacionesOperar, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	// Define los claims base para los diferentes roles y permisos
	ahora := time.Now()
	expiracion := jwt.NewNumericDate(ahora.Add(15 * time.Minute))
	emision := jwt.NewNumericDate(ahora)

	baseClaims := func(rol string, permisos []string) middleware.ClaimsJWT {
		return middleware.ClaimsJWT{
			Rol:      rol,
			Permisos: permisos,
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   "usuario-prueba",
				IssuedAt:  emision,
				ExpiresAt: expiracion,
			},
		}
	}

	// Genera tokens JWT de prueba para diferentes roles y permisos
	tokenLector := firmarTokenPrueba(t, llavePrivada, baseClaims("lector", nil))
	tokenOperador := firmarTokenPrueba(t, llavePrivada, baseClaims("operador", nil))
	tokenAdmin := firmarTokenPrueba(t, llavePrivada, baseClaims("admin", nil))
	tokenInvitado := firmarTokenPrueba(t, llavePrivada, baseClaims("invitado", nil))
	tokenScope := firmarTokenPrueba(t, llavePrivada, middleware.ClaimsJWT{
		Scope:            "notificaciones:leer notificaciones:operar",
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: expiracion},
	})

	tokenRoleArray := firmarTokenPrueba(t, llavePrivada, middleware.ClaimsJWT{
		Role:             "usuario",
		Roles:            []string{"servicio"},
		Permissions:      []string{"extra:permiso"},
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: expiracion},
	})

	tokenExpirado := firmarTokenPrueba(t, llavePrivada, middleware.ClaimsJWT{
		Rol: "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(ahora.Add(-5 * time.Minute)),
		},
	})

	// Define los casos de prueba para diferentes combinaciones de método HTTP, ruta, token y estado esperado
	casos := []struct {
		nombre         string
		metodo         string
		ruta           string
		token          string
		usarCookie     bool
		estadoEsperado int
	}{
		{"publico_healthz_sin_token", http.MethodGet, "/healthz", "", false, http.StatusOK},
		{"sin_token_GET_401", http.MethodGet, rutaNotificacionesV1, "", false, http.StatusUnauthorized},
		{"sin_token_POST_401", http.MethodPost, rutaNotificacionesV1, "", false, http.StatusUnauthorized},
		{"token_expirado_GET_401", http.MethodGet, rutaNotificacionesV1, tokenExpirado, false, http.StatusUnauthorized},
		{"token_malformado_POST_401", http.MethodPost, rutaNotificacionesV1, "token.invalido.firmado", false, http.StatusUnauthorized},
		{"rol_invitado_GET_403", http.MethodGet, rutaNotificacionesV1, tokenInvitado, false, http.StatusForbidden},
		{"rol_invitado_POST_403", http.MethodPost, rutaNotificacionesV1, tokenInvitado, false, http.StatusForbidden},
		{"rol_lector_GET_200", http.MethodGet, rutaNotificacionesV1, tokenLector, false, http.StatusOK},
		{"rol_lector_POST_403", http.MethodPost, rutaNotificacionesV1, tokenLector, false, http.StatusForbidden},
		{"rol_operador_GET_200", http.MethodGet, rutaNotificacionesV1, tokenOperador, false, http.StatusOK},
		{"rol_operador_POST_201", http.MethodPost, rutaNotificacionesV1, tokenOperador, false, http.StatusCreated},
		{"rol_admin_GET_200", http.MethodGet, rutaNotificacionesV1, tokenAdmin, false, http.StatusOK},
		{"rol_admin_POST_201", http.MethodPost, rutaNotificacionesV1, tokenAdmin, false, http.StatusCreated},
		{"cookie_sesion_admin_POST_201", http.MethodPost, rutaNotificacionesV1, tokenAdmin, true, http.StatusCreated},
		{"claims_scope_POST_201", http.MethodPost, rutaNotificacionesV1, tokenScope, false, http.StatusCreated},
		{"claims_roles_array_POST_201", http.MethodPost, rutaNotificacionesV1, tokenRoleArray, false, http.StatusCreated},
	}

	// Ejecuta cada caso de prueba en paralelo utilizando subtests
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			// Crea una solicitud HTTP de prueba con el método, ruta y token especificados
			req := httptest.NewRequest(tc.metodo, tc.ruta, strings.NewReader(`{}`))
			if tc.token != "" {
				if tc.usarCookie {
					req.AddCookie(&http.Cookie{Name: "session", Value: tc.token})

				} else {
					req.Header.Set("Authorization", "Bearer "+tc.token)
				}
			}

			// Crea un ResponseRecorder para capturar la respuesta del servidor
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.estadoEsperado {
				t.Fatalf("esperado HTTP %d, obtenido HTTP %d (body: %s)", tc.estadoEsperado, rec.Code, rec.Body.String())
			}

			// Verifica que el Content-Type sea application/problem+json para respuestas 401 y 403
			if tc.estadoEsperado == http.StatusUnauthorized || tc.estadoEsperado == http.StatusForbidden {
				ct := rec.Header().Get("Content-Type")
				if !strings.Contains(ct, "application/problem+json") {
					t.Fatalf("esperado Content-Type application/problem+json, obtenido %q", ct)
				}
			}
		})
	}
}

// TestSetupRouterYAuthConfig prueba la configuración del router y del autenticador JWT en diferentes entornos
func TestSetupRouterYAuthConfig(t *testing.T) {
	t.Setenv("AUTH_JWKS_URL", "")
	t.Setenv("API_ENV", "dev")

	// Guarda la configuración de la base de datos anterior y la restaura al final del test
	dbAnterior := config.DB
	config.DB = nil
	t.Cleanup(func() { config.DB = dbAnterior })

	router := setupRouter()

	// Verifica que las rutas /healthz y /readyz respondan con los códigos esperados
	reqHealth := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recHealth := httptest.NewRecorder()
	router.ServeHTTP(recHealth, reqHealth)
	if recHealth.Code != http.StatusOK {
		t.Fatalf("esperado 200 en /healthz, obtenido %d", recHealth.Code)
	}

	reqReady := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	recReady := httptest.NewRecorder()
	router.ServeHTTP(recReady, reqReady)
	if recReady.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperado 503 en /readyz sin DB, obtenido %d", recReady.Code)
	}

	// Verifica que el autenticador JWT se cree correctamente en entorno dev incluso con AUTH_JWKS_URL vacío
	t.Setenv("API_ENV", "prod")
	if _, err := middleware.NuevoAutenticadorJWT(""); err == nil {
		t.Fatal("esperado error cuando AUTH_JWKS_URL está vacío en prod")
	}

	if _, err := middleware.NuevoAutenticadorJWT("://url-invalida"); err == nil {
		t.Fatal("esperado error con URL JWKS malformada")
	}
}
