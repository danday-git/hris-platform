package email

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/smtp"
	"strings"

	"github.com/danday-git/hris-platform/internal/config"
	"github.com/rs/zerolog"
)

// Message represents an outbound email payload.
type Message struct {
	To       []string
	Subject  string
	TextBody string
	HTMLBody string
}

// Service abstracts transactional email delivery.
type Service interface {
	Send(ctx context.Context, msg Message) error
}

// New constructs the configured Email Service.
func New(cfg config.EmailConfig, logger zerolog.Logger) (Service, error) {
	switch cfg.Driver {
	case "log":
		return &LogSender{cfg: cfg, logger: logger}, nil
	case "smtp":
		return &SMTPSender{cfg: cfg}, nil
	default:
		return nil, fmt.Errorf("unsupported email driver: %s", cfg.Driver)
	}
}

// LogSender logs outbound emails instead of sending over the network (development/testing).
type LogSender struct {
	cfg    config.EmailConfig
	logger zerolog.Logger
}

func (s *LogSender) Send(_ context.Context, msg Message) error {
	s.logger.Info().
		Str("driver", "log").
		Str("from", s.cfg.FromAddress).
		Strs("to", msg.To).
		Str("subject", msg.Subject).
		Msg("email dispatched (log driver)")
	return nil
}

// SMTPSender delivers email over SMTP (with optional STARTTLS and PLAIN auth).
type SMTPSender struct {
	cfg config.EmailConfig
}

func (s *SMTPSender) Send(_ context.Context, msg Message) error {
	if len(msg.To) == 0 {
		return fmt.Errorf("email recipient is required")
	}
	addr := fmt.Sprintf("%s:%d", s.cfg.SMTPHost, s.cfg.SMTPPort)

	body := msg.TextBody
	contentType := "text/plain; charset=UTF-8"
	if msg.HTMLBody != "" {
		body = msg.HTMLBody
		contentType = "text/html; charset=UTF-8"
	}

	raw := fmt.Sprintf(
		"From: %s <%s>\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\n\r\n%s",
		s.cfg.FromName,
		s.cfg.FromAddress,
		strings.Join(msg.To, ", "),
		msg.Subject,
		contentType,
		body,
	)

	c, err := smtp.Dial(addr)
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	defer func() { _ = c.Close() }()

	if s.cfg.SMTPUseTLS {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(&tls.Config{ServerName: s.cfg.SMTPHost, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("smtp starttls: %w", err)
			}
		}
	}
	if s.cfg.SMTPUser != "" {
		auth := smtp.PlainAuth("", s.cfg.SMTPUser, s.cfg.SMTPPass, s.cfg.SMTPHost)
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := c.Mail(s.cfg.FromAddress); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	for _, rcpt := range msg.To {
		if err := c.Rcpt(rcpt); err != nil {
			return fmt.Errorf("smtp rcpt %s: %w", rcpt, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write([]byte(raw)); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	return c.Quit()
}
