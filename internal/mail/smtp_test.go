package mail

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
)

func startMockSMTPServer(t *testing.T) (host string, port int, received *strings.Builder, closeFn func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed starting mock SMTP listener: %v", err)
	}
	var sb strings.Builder
	done := make(chan struct{})

	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		r := bufio.NewReader(conn)
		_, _ = fmt.Fprintf(conn, "220 mock-smtp ESMTP\r\n")
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			sb.WriteString(line)
			if inData {
				if strings.TrimSpace(line) == "." {
					inData = false
					_, _ = fmt.Fprintf(conn, "250 OK queued\r\n")
				}
				continue
			}
			upper := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				_, _ = fmt.Fprintf(conn, "250-mock-smtp\r\n250 OK\r\n")
			case strings.HasPrefix(upper, "MAIL FROM:"), strings.HasPrefix(upper, "RCPT TO:"):
				_, _ = fmt.Fprintf(conn, "250 OK\r\n")
			case upper == "DATA":
				inData = true
				_, _ = fmt.Fprintf(conn, "354 End data with <CR><LF>.<CR><LF>\r\n")
			case upper == "QUIT":
				_, _ = fmt.Fprintf(conn, "221 Bye\r\n")
				return
			default:
				_, _ = fmt.Fprintf(conn, "250 OK\r\n")
			}
		}
	}()

	h, pStr, _ := net.SplitHostPort(ln.Addr().String())
	p, _ := strconv.Atoi(pStr)
	return h, p, &sb, func() {
		_ = ln.Close()
		<-done
	}
}

func TestSendEmail_Validation(t *testing.T) {
	if err := SendEmail(SMTPConfig{}, []string{"a@b.com"}, "S", "B", nil); err == nil {
		t.Errorf("expected error when SMTP host is empty")
	}
	if err := SendEmail(SMTPConfig{Host: "127.0.0.1"}, nil, "S", "B", nil); err == nil {
		t.Errorf("expected error when recipients are empty")
	}
}

func TestSendEmail_MockSMTPWithAttachmentAndHeaderSanitization(t *testing.T) {
	host, port, received, closeFn := startMockSMTPServer(t)
	defer closeFn()

	cfg := SMTPConfig{
		Host:   host,
		Port:   port,
		From:   "paperless@test.local",
		UseTLS: false,
	}
	att := []Attachment{
		{
			Filename: "invoice.pdf",
			MimeType: "application/pdf",
			Data:     []byte("%PDF-1.4 mock attachment"),
		},
	}

	err := SendEmail(cfg, []string{"user@test.local"}, "Test\r\nInjected: bad", "Hello body", att)
	if err != nil {
		t.Fatalf("SendEmail failed: %v", err)
	}

	raw := received.String()
	if !strings.Contains(raw, "Subject: TestInjected: bad") {
		t.Errorf("expected sanitized Subject header, got:\n%s", raw)
	}
	if !strings.Contains(raw, "invoice.pdf") {
		t.Errorf("expected attachment filename in MIME payload, got:\n%s", raw)
	}
	if !strings.Contains(raw, "Hello body") {
		t.Errorf("expected body text in MIME payload, got:\n%s", raw)
	}
}
