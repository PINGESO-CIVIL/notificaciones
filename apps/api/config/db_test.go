package config

import "testing"

// TestConnectDB verifica que ConnectDB inicialice el pool sin ejecutar migraciones en runtime
func TestConnectDB(t *testing.T) {
	ConnectDB()

	if DB == nil {
		t.Fatal("Se esperaba un pool pgxpool.Pool inicializado")
	}
}

// TestValidarConfiguracion verifica la validación de API_PORT
func TestValidarConfiguracion(t *testing.T) {
	t.Setenv("API_PORT", "")
	if err := ValidarConfiguracion(); err != nil {
		t.Errorf("API_PORT vacío debería usar el valor por defecto, obtuve %v", err)
	}

	t.Setenv("API_PORT", "80 80")
	if err := ValidarConfiguracion(); err == nil {
		t.Error("se esperaba error con API_PORT que contiene espacios")
	}
}
