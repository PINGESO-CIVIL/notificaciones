package mailer

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"
)

// EmailSender abstrae el despacho de correos electrónicos
type EmailSender interface {
	EnviarCorreo(ctx context.Context, destinatario, asunto, cuerpo string) error
}

// SMTPSender implementa EmailSender usando el protocolo SMTP estándar con timeout de 5s
type SMTPSender struct {
	host    string
	port    string
	user    string
	pass    string
	from    string
	timeout time.Duration
}

// NuevoSMTPSender lee las variables SMTP_* del entorno (compatible con Mailpit y servidores externos)
func NuevoSMTPSender() *SMTPSender {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	if host == "" {
		host = "localhost"
	}

	port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	if port == "" {
		port = "1025"
	}

	from := strings.TrimSpace(os.Getenv("SMTP_FROM"))
	if from == "" {
		from = "no-responder@notificaciones.local"
	}

	user := strings.TrimSpace(os.Getenv("SMTP_USER"))
	pass := strings.TrimSpace(os.Getenv("SMTP_PASS"))
	if user == "replace-with-smtp-user" {
		user = ""
		pass = ""
	}

	return &SMTPSender{
		host:    host,
		port:    port,
		user:    user,
		pass:    pass,
		from:    from,
		timeout: 5 * time.Second,
	}
}

// EnviarCorreo abre conexión TCP con timeout, negocia SMTP y despacha el mensaje RFC 5322
func (s *SMTPSender) EnviarCorreo(ctx context.Context, destinatario, asunto, cuerpo string) error {
	direccion := net.JoinHostPort(s.host, s.port)

	// Abrir conexión TCP con timeout
	dialer := net.Dialer{Timeout: s.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", direccion)
	if err != nil {
		return fmt.Errorf("no se pudo conectar al servidor SMTP: %w", err)
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(s.timeout))

	// Negociar protocolo SMTP
	cliente, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return fmt.Errorf("error iniciando sesión SMTP: %w", err)
	}
	defer func() { _ = cliente.Quit() }()

	if s.user != "" && s.pass != "" {
		auth := smtp.PlainAuth("", s.user, s.pass, s.host)
		if err := cliente.Auth(auth); err != nil {
			return fmt.Errorf("autenticación SMTP rechazada: %w", err)
		}
	}

	if err := cliente.Mail(s.from); err != nil {
		return fmt.Errorf("remitente SMTP rechazado: %w", err)
	}

	if err := cliente.Rcpt(destinatario); err != nil {
		return fmt.Errorf("destinatario SMTP rechazado: %w", err)
	}

	escritor, err := cliente.Data()
	if err != nil {
		return fmt.Errorf("error abriendo cuerpo SMTP: %w", err)
	}

	// Construir mensaje RFC 5322 con encabezados y cuerpo
	mensaje := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=\"UTF-8\"\r\n\r\n%s\r\n",
		s.from, destinatario, asunto, cuerpo,
	)

	if _, err := escritor.Write([]byte(mensaje)); err != nil {
		_ = escritor.Close()
		return fmt.Errorf("error escribiendo contenido SMTP: %w", err)
	}

	if err := escritor.Close(); err != nil {
		return fmt.Errorf("error confirmando envío SMTP: %w", err)
	}

	return nil
}
