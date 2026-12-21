package email

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"time"

	"github.com/shimozukuri/ergoryth/backend/internal/application/outbox"
)

var _ outbox.Sender = (*Sender)(nil)

type Sender struct {
	conf Config
}

func NewSender(conf Config) *Sender {
	return &Sender{
		conf: conf,
	}
}

func (s *Sender) Send(
	ctx context.Context,
	notification outbox.Notification,
) error {
	addr := net.JoinHostPort(s.conf.Host, s.conf.Port)

	dialer := net.Dialer{}

	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer conn.Close()

	stop := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stop()

	client, err := smtp.NewClient(conn, s.conf.Host)
	if err != nil {
		return fmt.Errorf("create SMTP client: %w", err)
	}

	if err := client.StartTLS(&tls.Config{
		ServerName: s.conf.Host,
		MinVersion: tls.VersionTLS12,
	}); err != nil {
		return fmt.Errorf("secure SMTP connection: %w", err)
	}

	auth := smtp.PlainAuth(
		"",
		s.conf.Username,
		s.conf.Password,
		s.conf.Host,
	)

	if err := client.Auth(auth); err != nil {
		return fmt.Errorf("authenticate SMTP client: %w", err)
	}

	if err := client.Mail(s.conf.From); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}

	if err := client.Rcpt(s.conf.To); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("initialize SMTP message: %w", err)
	}

	headers := fmt.Sprintf(
		"From: %s\r\n"+
			"To: %s\r\n"+
			"Date: %s\r\n"+
			"Subject: New lead | Ergoryth\r\n"+
			"MIME-Version: 1.0\r\n"+
			"Content-Type: text/plain; charset=UTF-8\r\n"+
			"Content-Transfer-Encoding: quoted-printable\r\n\r\n",
		s.conf.From,
		s.conf.To,
		time.Now().UTC().Format(time.RFC1123Z),
	)

	if _, err := io.WriteString(writer, headers); err != nil {
		return fmt.Errorf("write SMTP headers: %w", err)
	}

	encoder := quotedprintable.NewWriter(writer)

	if _, err := io.WriteString(
		encoder,
		buildMessage(notification),
	); err != nil {
		return fmt.Errorf("write SMTP message: %w", err)
	}

	if err := encoder.Close(); err != nil {
		return fmt.Errorf("encode SMTP message: %w", err)
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("send SMTP message: %w", err)
	}

	_ = client.Quit()

	return nil
}
