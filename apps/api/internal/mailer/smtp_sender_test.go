package mailer

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
)

// TestNuevoSMTPSenderConfiguracion verifica que NuevoSMTPSender lea correctamente las variables de entorno
func TestNuevoSMTPSenderConfiguracion(t *testing.T) {
	t.Setenv("SMTP_HOST", "smtp.ejemplo.cl")
	t.Setenv("SMTP_PORT", "2525")
	t.Setenv("SMTP_USER", "usuario")
	t.Setenv("SMTP_PASS", "secreto")
	t.Setenv("SMTP_FROM", "sistema@ejemplo.cl")

	s := NuevoSMTPSender()
	if s.host != "smtp.ejemplo.cl" || s.port != "2525" || s.user != "usuario" || s.from != "sistema@ejemplo.cl" {
		t.Fatalf("configuración SMTP inesperada: %+v", s)
	}
}

// TestEnviarCorreoExitoYError verifica que EnviarCorreo funcione correctamente y maneje errores de conexión
func TestEnviarCorreoExitoYError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("error abriendo socket de prueba: %v", err)
	}
	defer func() { _ = ln.Close() }()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			go func(c net.Conn) {
				defer c.Close()
				lector := bufio.NewReader(c)
				_, _ = c.Write([]byte("220 localhost ESMTP\r\n"))
				for {
					linea, err := lector.ReadString('\n')
					if err != nil {
						return
					}

					cmd := strings.ToUpper(strings.TrimSpace(linea))
					switch {
					case strings.HasPrefix(cmd, "EHLO"):
						_, _ = c.Write([]byte("250-localhost\r\n250 AUTH PLAIN\r\n"))

					case strings.HasPrefix(cmd, "AUTH"):
						_, _ = c.Write([]byte("235 Authentication succeeded\r\n"))

					case strings.HasPrefix(cmd, "MAIL FROM"), strings.HasPrefix(cmd, "RCPT TO"):
						_, _ = c.Write([]byte("250 OK\r\n"))

					case cmd == "DATA":
						_, _ = c.Write([]byte("354 End data\r\n"))

						for {
							l, err := lector.ReadString('\n')
							if err != nil || strings.TrimSpace(l) == "." {
								break
							}
						}

						_, _ = c.Write([]byte("250 Queued\r\n"))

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

	host, port, _ := net.SplitHostPort(ln.Addr().String())
	t.Setenv("SMTP_HOST", host)
	t.Setenv("SMTP_PORT", port)
	t.Setenv("SMTP_USER", "user")
	t.Setenv("SMTP_PASS", "pass")

	sender := NuevoSMTPSender()
	if err := sender.EnviarCorreo(context.Background(), "destino@usach.cl", "Asunto", "Cuerpo"); err != nil {
		t.Fatalf("se esperaba envío exitoso, obtuve error: %v", err)
	}

	// Cerrar servidor para verificar manejo de error de conexión
	_ = ln.Close()
	if err := sender.EnviarCorreo(context.Background(), "destino@usach.cl", "Asunto", "Cuerpo"); err == nil {
		t.Error("se esperaba error al conectar a servidor SMTP cerrado")
	}
}
