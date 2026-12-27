package notifier_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"net/smtp"
	"slices"
	"testing"

	"github.com/luo6667/fantasy-hub/server/internal/config"
	"github.com/luo6667/fantasy-hub/server/internal/notifier"
)

type fakeSMTPSession struct {
	order []string
	data  bytes.Buffer
}

func (s *fakeSMTPSession) Auth(auth smtp.Auth) error {
	mechanism, _, err := auth.Start(&smtp.ServerInfo{Name: "smtp.example", TLS: true})
	if err != nil || mechanism != "PLAIN" {
		return errors.New("expected PLAIN authentication on TLS")
	}
	s.order = append(s.order, "auth")
	return nil
}
func (s *fakeSMTPSession) Mail(address string) error {
	s.order = append(s.order, "from:"+address)
	return nil
}
func (s *fakeSMTPSession) Rcpt(address string) error {
	s.order = append(s.order, "to:"+address)
	return nil
}
func (s *fakeSMTPSession) Data() (io.WriteCloser, error) {
	s.order = append(s.order, "data")
	return fakeSMTPData{s}, nil
}
func (s *fakeSMTPSession) Quit() error {
	s.order = append(s.order, "quit")
	return errors.New("connection closed after DATA was accepted")
}
func (s *fakeSMTPSession) Close() error {
	s.order = append(s.order, "close")
	return nil
}

type fakeSMTPData struct{ session *fakeSMTPSession }

func (d fakeSMTPData) Write(p []byte) (int, error) { return d.session.data.Write(p) }
func (d fakeSMTPData) Close() error {
	d.session.order = append(d.session.order, "accepted")
	return nil
}

func TestSMTPMailerSendsMIMEMessageThroughMockSession(t *testing.T) {
	mock := &fakeSMTPSession{}
	mailer := notifier.NewSMTPMailer(config.SMTP{
		Host: "smtp.example", Port: 465, User: "local-user", Password: "test-secret",
		From: "Fantasy Hub <from@example.com>", To: "Reader <reader@example.com>, second@example.com",
	}, func(ctx context.Context, host string, port int) (notifier.SMTPSession, error) {
		if _, ok := ctx.Deadline(); !ok || host != "smtp.example" || port != 465 {
			t.Errorf("unexpected SMTP session destination %s:%d", host, port)
		}
		return mock, nil
	})
	const subject, text = "热点周报", "本周摘要"
	if err := mailer.Send(context.Background(), subject, text); err != nil {
		t.Fatal(err)
	}
	want := []string{"auth", "from:from@example.com", "to:reader@example.com", "to:second@example.com", "data", "accepted", "quit", "close"}
	if !slices.Equal(mock.order, want) {
		t.Errorf("SMTP actions=%v, want %v", mock.order, want)
	}
	message, err := mail.ReadMessage(bytes.NewReader(mock.data.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	decodedSubject, err := (&mime.WordDecoder{}).DecodeHeader(message.Header.Get("Subject"))
	if err != nil || decodedSubject != subject {
		t.Errorf("subject=%q, err=%v", decodedSubject, err)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	if err != nil || string(body) != text {
		t.Errorf("body=%s, err=%v", body, err)
	}
}

func TestSMTPMailerSkipsDialForDisabledAndInvalidMessages(t *testing.T) {
	dial := func(context.Context, string, int) (notifier.SMTPSession, error) {
		t.Fatal("unexpected SMTP network dial")
		return nil, nil
	}
	if err := notifier.NewSMTPMailer(config.SMTP{}, dial).Send(context.Background(), "日报", "body"); !errors.Is(err, notifier.ErrSMTPDisabled) {
		t.Errorf("disabled mailer returned %v", err)
	}
	cfg := config.SMTP{Host: "smtp.example", Port: 465, From: "from@example.com", To: "to@example.com"}
	if err := notifier.NewSMTPMailer(cfg, dial).Send(context.Background(), "日报\r\nBcc: extra@example.com", "body"); err == nil {
		t.Error("expected invalid subject error")
	}
}
