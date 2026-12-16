package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// main genera un servidor JWKS de prueba y tokens JWT firmados para pruebas de autenticación y autorización
func main() {
	// Genera una clave RSA para firmar tokens JWT de prueba
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		log.Fatal(err)
	}

	// Función auxiliar para firmar tokens JWT con un rol específico y expiración de 2 horas
	firmar := func(rol string) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"sub": "demo-hito2",
			"rol": rol,
			"iat": time.Now().Unix(),
			"exp": time.Now().Add(2 * time.Hour).Unix(),
		})

		tok.Header["kid"] = "dev-key-1"
		s, err := tok.SignedString(priv)
		if err != nil {
			log.Fatal(err)
		}

		return s
	}

	// Imprime tokens de prueba para diferentes roles y escenarios de expiración
	fmt.Println("=== TOKEN ADMIN (notificaciones:leer + notificaciones:operar) ===")
	fmt.Println(firmar("admin"))
	fmt.Println("\n=== TOKEN LECTOR (solo notificaciones:leer -> devuelve 403 en POST) ===")
	fmt.Println(firmar("lector"))
	fmt.Println("\nServidor JWKS activo en http://0.0.0.0:9099/.well-known/jwks.json")

	// Configura un JWKS con la clave pública generada y sirve el endpoint JWKS para pruebas de autenticación
	jwks := map[string]any{
		"keys": []map[string]any{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "dev-key-1",
			"n": base64.RawURLEncoding.EncodeToString(priv.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.E)).Bytes()),
		}},
	}

	// Inicia un servidor HTTP que sirve el JWKS en la ruta /.well-known/jwks.json para pruebas de autenticación JWT
	http.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	})

	log.Fatal(http.ListenAndServe(":9099", nil))
}
