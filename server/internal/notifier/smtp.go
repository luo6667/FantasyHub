package notifier

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/config"
)

var ErrSMTPDisabled = errors.New("SMTP notification is disabled")

type SMTPSession interface {
	Auth(smtp.Auth) error
	Mail(string) error
	Rcpt(string) error
	Data() (io.WriteCloser, error)
	Quit() error
	Close() error
}

// SMTPDialer opens a session with TLS already negotiated.
type SMTPDialer func(context.Context, string, int) (SMTPSession, error)

type SMTPMailer struct {
	config config.SMTP
	dial   SMTPDialer
}

func NewSMTPMailer(cfg config.SMTP, dial SMTPDialer) SMTPMailer {
	if dial == nil {
		dial = dialSMTP
	}
	return SMTPMailer{config: cfg, dial: dial}
}

func (m SMTPMailer) Enabled() bool { return strings.TrimSpace(m.config.Host) != "" }

func (m SMTPMailer) Send(ctx context.Context, subject, body string) error {
	if !m.Enabled() {
		return ErrSMTPDisabled
	}
	cfg := m.config
	if cfg.Port < 1 || cfg.Port > 65535 || (cfg.Password != "" && cfg.User == "") {
		return errors.New("invalid SMTP port or credentials configuration")
	}
	if strings.TrimSpace(subject) == "" || strings.ContainsAny(subject, "\r\n") {
		return errors.New("invalid SMTP subject")
	}
	if strings.ContainsAny(cfg.From+cfg.To, "\r\n") {
		return errors.New("invalid SMTP address header")
	}
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return errors.New("invalid SMTP sender address")
	}
	to, err := mail.ParseAddressList(cfg.To)
	if err != nil || len(to) == 0 {
		return errors.New("invalid SMTP recipient list")
	}
	message, err := encodeMessage(from, to, subject, body, time.Now())
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	client, err := m.dial(ctx, cfg.Host, cfg.Port)
	if err != nil {
		return fmt.Errorf("open SMTP session: %w", err)
	}
	defer client.Close()
	if cfg.User != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.User, cfg.Password, cfg.Host)); err != nil {
			return fmt.Errorf("authenticate SMTP session: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	for _, recipient := range to {
		if err := client.Rcpt(recipient.Address); err != nil {
			return fmt.Errorf("set SMTP recipient: %w", err)
		}
	}
	data, err := client.Data()
	if err != nil {
		return fmt.Errorf("start SMTP message: %w", err)
	}
	if _, err := data.Write(message); err != nil {
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err := data.Close(); err != nil {
		return fmt.Errorf("SMTP relay did not accept message: %w", err)
	}
	// DATA was accepted. A subsequent QUIT failure must not retry the email.
	_ = client.Quit()
	return nil
}

func encodeMessage(from *mail.Address, to []*mail.Address, subject, body string, now time.Time) ([]byte, error) {
	recipients := make([]string, 0, len(to))
	for _, recipient := range to {
		recipients = append(recipients, recipient.String())
	}
	var message bytes.Buffer
	fmt.Fprintf(&message, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n",
		from.String(), strings.Join(recipients, ", "), mime.QEncoding.Encode("UTF-8", subject), now.Format(time.RFC1123Z))
	message.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	writer := quotedprintable.NewWriter(&message)
	if _, err := io.WriteString(writer, body); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return message.Bytes(), nil
}

type smtpConnection struct {
	*smtp.Client
	stopCancel func() bool
}

func (c smtpConnection) Close() error {
	c.stopCancel()
	return c.Client.Close()
}

func dialSMTP(ctx context.Context, host string, port int) (SMTPSession, error) {
	address := net.JoinHostPort(host, strconv.Itoa(port))
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	// Keep cancellation and deadlines effective for the whole SMTP session.
	stopCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
	handedOff := false
	defer func() {
		if !handedOff {
			stopCancel()
			_ = conn.Close()
		}
	}()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return nil, err
		}
	}
	var transport net.Conn = conn
	if port == 465 {
		secured := tls.Client(conn, tlsConfig)
		if err := secured.HandshakeContext(ctx); err != nil {
			return nil, err
		}
		transport = secured
	}
	client, err := smtp.NewClient(transport, host)
	if err != nil {
		return nil, err
	}
	if port != 465 {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return nil, errors.New("SMTP relay does not support STARTTLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return nil, err
		}
	}
	handedOff = true
	return smtpConnection{Client: client, stopCancel: stopCancel}, nil
}
