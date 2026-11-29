package core

import (
	"crypto/tls"
	"encoding/base64"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"
)

// Padanan lib/mail.ts: email lewat SMTP (SMTP_HOST, SMTP_PORT, SMTP_USER, SMTP_PASS, SMTP_FROM di .env).

func MailConfigured() bool {
	return os.Getenv("SMTP_HOST") != "" && os.Getenv("SMTP_USER") != "" && os.Getenv("SMTP_PASS") != "" && os.Getenv("SMTP_FROM") != ""
}

// EmailFlowsEnabled: reset password dan verifikasi daftar butuh SMTP dan APP_URL.
func EmailFlowsEnabled() bool { return MailConfigured() && os.Getenv("APP_URL") != "" }

func addrOf(from string) string {
	if i := strings.LastIndex(from, "<"); i >= 0 {
		return strings.TrimSuffix(strings.TrimSpace(from[i+1:]), ">")
	}
	return strings.TrimSpace(from)
}

// SendMail: false bila gagal, tanpa membocorkan detail SMTP ke pengguna.
func SendMail(to, subject, text string) bool {
	if !MailConfigured() || strings.ContainsAny(to, "\r\n") {
		return false
	}
	host, port := os.Getenv("SMTP_HOST"), os.Getenv("SMTP_PORT")
	if port == "" {
		port = "465"
	}
	from := os.Getenv("SMTP_FROM")
	msg := "From: " + from + "\r\nTo: " + to + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", subject) +
		"\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
		wrap76(base64.StdEncoding.EncodeToString([]byte(text)))
	auth := smtp.PlainAuth("", os.Getenv("SMTP_USER"), os.Getenv("SMTP_PASS"), host)
	var err error
	if port == "465" {
		err = sendTLS(host+":"+port, host, auth, addrOf(from), to, []byte(msg))
	} else {
		err = smtp.SendMail(host+":"+port, auth, addrOf(from), []string{to}, []byte(msg))
	}
	if err != nil {
		slog.Error("Kirim email gagal", "err", err)
		return false
	}
	return true
}

func wrap76(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	b.WriteString(s)
	return b.String()
}

func sendTLS(addr, host string, auth smtp.Auth, from, to string, msg []byte) error {
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second}, "tcp", addr, &tls.Config{ServerName: host})
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Auth(auth); err != nil {
		return err
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
