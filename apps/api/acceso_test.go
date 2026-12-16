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

const kidPrueba = "clave-prueba-hito2"

// iniciarServidorJWKS inicia un servidor HTTP de prueba que sirve un JWKS con una clave RSA pública para pruebas de autenticación JWT
func iniciarServidorJWKS(t *testing.T, pub *rsa.PublicKey) *httptest.Server {
	// Configura un servidor HTTP de prueba que devuelve un JWKS con la clave pública proporcionada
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

	// Inicia un servidor HTTP de prueba que devuelve el JWKS en formato JSON
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))

	t.Cleanup(srv.Close)
	return srv
}

// firmarTokenPrueba genera un token JWT firmado con la clave privada proporcionada y los claims especificados, para pruebas de autenticación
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

// TestMatrizAccesoPorRol prueba la matriz de acceso por rol y permisos para las rutas protegidas de la API
func TestMatrizAccesoPorRol(t *testing.T) {
	// Genera una clave RSA para firmar tokens de prueba y configura un servidor JWKS simulado
	llavePrivada, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("error generando llave RSA: %v", err)
	}
	srvJWKS := iniciarServidorJWKS(t, &llavePrivada.PublicKey)

	auth, err := middleware.NuevoAutenticadorJWT(srvJWKS.URL)
	if err != nil {
		t.Fatalf("error creando autenticador: %v", err)
	}

	// Configura un enrutador HTTP de prueba con rutas protegidas por permisos y middlewares de autenticación
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("GET /api/v1/notificaciones", auth.RequerirPermiso(middleware.PermisoNotificacionesLeer, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	mux.HandleFunc("POST /api/v1/notificaciones", auth.RequerirPermiso(middleware.PermisoNotificacionesOperar, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	// Genera tokens de prueba para diferentes roles y escenarios de expiración
	ahora := time.Now()
	baseClaims := func(rol string, permisos []string) middleware.ClaimsJWT {
		return middleware.ClaimsJWT{
			Rol:      rol,
			Permisos: permisos,
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   "usuario-prueba",
				IssuedAt:  jwt.NewNumericDate(ahora),
				ExpiresAt: jwt.NewNumericDate(ahora.Add(15 * time.Minute)),
			},
		}
	}

	tokenLector := firmarTokenPrueba(t, llavePrivada, baseClaims("lector", nil))
	tokenOperador := firmarTokenPrueba(t, llavePrivada, baseClaims("operador", nil))
	tokenAdmin := firmarTokenPrueba(t, llavePrivada, baseClaims("admin", nil))
	tokenInvitado := firmarTokenPrueba(t, llavePrivada, baseClaims("invitado", nil))
	tokenExpirado := firmarTokenPrueba(t, llavePrivada, middleware.ClaimsJWT{
		Rol: "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(ahora.Add(-5 * time.Minute)),
		},
	})

	// Define los casos de prueba para diferentes combinaciones de método HTTP, ruta, token y permisos esperados
	casos := []struct {
		nombre         string
		metodo         string
		ruta           string
		token          string
		usarCookie     bool
		estadoEsperado int
	}{
		{"publico_healthz_sin_token", http.MethodGet, "/healthz", "", false, http.StatusOK},
		{"sin_token_GET_401", http.MethodGet, "/api/v1/notificaciones", "", false, http.StatusUnauthorized},
		{"sin_token_POST_401", http.MethodPost, "/api/v1/notificaciones", "", false, http.StatusUnauthorized},
		{"token_expirado_GET_401", http.MethodGet, "/api/v1/notificaciones", tokenExpirado, false, http.StatusUnauthorized},
		{"token_malformado_POST_401", http.MethodPost, "/api/v1/notificaciones", "token.invalido.firmado", false, http.StatusUnauthorized},
		{"rol_invitado_GET_403", http.MethodGet, "/api/v1/notificaciones", tokenInvitado, false, http.StatusForbidden},
		{"rol_invitado_POST_403", http.MethodPost, "/api/v1/notificaciones", tokenInvitado, false, http.StatusForbidden},
		{"rol_lector_GET_200", http.MethodGet, "/api/v1/notificaciones", tokenLector, false, http.StatusOK},
		{"rol_lector_POST_403", http.MethodPost, "/api/v1/notificaciones", tokenLector, false, http.StatusForbidden},
		{"rol_operador_GET_200", http.MethodGet, "/api/v1/notificaciones", tokenOperador, false, http.StatusOK},
		{"rol_operador_POST_201", http.MethodPost, "/api/v1/notificaciones", tokenOperador, false, http.StatusCreated},
		{"rol_admin_GET_200", http.MethodGet, "/api/v1/notificaciones", tokenAdmin, false, http.StatusOK},
		{"rol_admin_POST_201", http.MethodPost, "/api/v1/notificaciones", tokenAdmin, false, http.StatusCreated},
		{"cookie_sesion_admin_POST_201", http.MethodPost, "/api/v1/notificaciones", tokenAdmin, true, http.StatusCreated},
	}

	// Ejecuta cada caso de prueba en paralelo para verificar la matriz de acceso por rol y permisos
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			// Crea una solicitud HTTP de prueba con el método, ruta y token especificados en el caso de prueba
			req := httptest.NewRequest(tc.metodo, tc.ruta, strings.NewReader(`{}`))
			if tc.token != "" {
				if tc.usarCookie {
					req.AddCookie(&http.Cookie{Name: "session", Value: tc.token})

				} else {
					req.Header.Set("Authorization", "Bearer "+tc.token)
				}
			}

			// Crea un ResponseRecorder para capturar la respuesta del servidor y ejecuta la solicitud a través del enrutador de prueba
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.estadoEsperado {
				t.Fatalf("esperado HTTP %d, obtenido HTTP %d (body: %s)", tc.estadoEsperado, rec.Code, rec.Body.String())
			}

			if tc.estadoEsperado == http.StatusUnauthorized || tc.estadoEsperado == http.StatusForbidden {
				ct := rec.Header().Get("Content-Type")
				if !strings.Contains(ct, "application/problem+json") {
					t.Fatalf("esperado Content-Type application/problem+json, obtenido %q", ct)
				}
			}
		})
	}
}

// TestSetupRouterYAuthConfig prueba la configuración del enrutador y la autenticación JWT en diferentes entornos y condiciones
func TestSetupRouterYAuthConfig(t *testing.T) {
	t.Setenv("AUTH_JWKS_URL", "")
	t.Setenv("API_ENV", "dev")

	// Guarda la configuración de la base de datos anterior y la restaura al final del test
	dbAnterior := config.DB
	config.DB = nil
	t.Cleanup(func() { config.DB = dbAnterior })

	router := setupRouter()

	// Verifica que las rutas de salud y readiness respondan correctamente según la configuración actual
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

	// Cambia el entorno a producción y verifica que se produzca un error al crear el autenticador JWT con una URL JWKS vacía o malformada
	t.Setenv("API_ENV", "prod")
	if _, err := middleware.NuevoAutenticadorJWT(""); err == nil {
		t.Fatal("esperado error cuando AUTH_JWKS_URL está vacío en prod")
	}

	if _, err := middleware.NuevoAutenticadorJWT("://url-invalida"); err == nil {
		t.Fatal("esperado error con URL JWKS malformada")
	}
}
