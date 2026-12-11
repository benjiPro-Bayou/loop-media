package mail

import (
	"bytes"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	from := &mail.Address{Name: "Loop", Address: "no-reply@loop.test"}
	to := &mail.Address{Address: "creator@loop.test"}
	msg, err := Format(from, to, "Your video was removed – appeal", "Hello,\nline two é", time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(bytes.NewReader(msg))
	if err != nil {
		t.Fatal(err)
	}
	subj, err := new(mailDecoder).decode(m.Header.Get("Subject"))
	if err != nil || subj != "Your video was removed – appeal" {
		t.Fatalf("subject %q %v", subj, err)
	}
	if m.Header.Get("From") != `"Loop" <no-reply@loop.test>` || m.Header.Get("To") != "<creator@loop.test>" ||
		!strings.HasSuffix(m.Header.Get("Message-ID"), "@loop.test>") || m.Header.Get("Auto-Submitted") != "auto-generated" {
		t.Fatalf("headers %v", m.Header)
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(m.Body))
	if string(body) != "Hello,\r\nline two é" {
		t.Fatalf("body %q", body)
	}
}

func TestFormatRefusesHeaderInjection(t *testing.T) {
	from := &mail.Address{Address: "a@loop.test"}
	if _, err := Format(from, from, "hi\r\nBcc: x@evil.test", "", time.Now()); err == nil {
		t.Fatal("a subject with a line break was accepted")
	}
}

func TestNewValidates(t *testing.T) {
	if _, err := New(Config{Addr: "mailpit", From: "Loop <a@loop.test>"}); err == nil {
		t.Fatal("an address without a port was accepted")
	}
	if _, err := New(Config{Addr: "mailpit:1025", From: "not an address"}); err == nil {
		t.Fatal("a bad From was accepted")
	}
	if _, err := New(Config{Addr: "mailpit:1025", From: "Loop <a@loop.test>"}); err != nil {
		t.Fatal(err)
	}
}

type mailDecoder struct{}

type mimeWordDecoder = mime.WordDecoder

func (mailDecoder) decode(s string) (string, error) {
	return new(mimeWordDecoder).DecodeHeader(s)
}
