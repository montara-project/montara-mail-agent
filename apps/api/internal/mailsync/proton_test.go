package mailsync

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	"montara-mail-agent/api/internal/app"
	"montara-mail-agent/api/internal/lib"
	"montara-mail-agent/api/internal/lib/constant"
	"montara-mail-agent/api/internal/models"
)

func selfSignedCert(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// serveFakeStartTLSIMAP mimics Proton Mail Bridge's IMAP listener: plain TCP
// greeting, STARTTLS upgrade with a self-signed cert, then LOGIN + LOGOUT.
func serveFakeStartTLSIMAP(t *testing.T, cert tls.Certificate, wantUser, wantPass string) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		r := bufio.NewReader(conn)
		writeLine := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		writeLine("* OK [CAPABILITY IMAP4rev1 STARTTLS LOGINDISABLED] Proton Bridge fake")

		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			parts := strings.SplitN(line, " ", 3)
			if len(parts) < 2 {
				continue
			}
			tag, cmd := parts[0], strings.ToUpper(parts[1])
			switch cmd {
			case "CAPABILITY":
				writeLine("* CAPABILITY IMAP4rev1 STARTTLS AUTH=PLAIN")
				writeLine(tag + " OK CAPABILITY completed")
			case "STARTTLS":
				writeLine(tag + " OK Begin TLS negotiation")
				tlsConn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}})
				if err := tlsConn.Handshake(); err != nil {
					return
				}
				conn = tlsConn
				r = bufio.NewReader(conn)
			case "LOGIN":
				if len(parts) == 3 && strings.Contains(parts[2], wantUser) && strings.Contains(parts[2], wantPass) {
					writeLine(tag + " OK LOGIN completed")
				} else {
					writeLine(tag + " NO Invalid credentials")
				}
			case "LOGOUT":
				writeLine("* BYE logging out")
				writeLine(tag + " OK LOGOUT completed")
				return
			default:
				writeLine(tag + " OK done")
			}
		}
	}()

	return ln.Addr().(*net.TCPAddr).Port
}

// serveFakeStartTLSSMTP mimics Proton Mail Bridge's SMTP listener on a
// non-587/non-465 port: plain TCP greeting, STARTTLS with a self-signed cert,
// then AUTH PLAIN and message delivery.
func serveFakeStartTLSSMTP(t *testing.T, cert tls.Certificate) (*fakeSMTP, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })

	f := &fakeSMTP{done: make(chan struct{})}
	go func() {
		defer close(f.done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		r := bufio.NewReader(conn)
		reply := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		reply("220 fake Proton Bridge ESMTP")
		upgraded := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			switch cmd := strings.ToUpper(strings.SplitN(line, " ", 2)[0]); cmd {
			case "EHLO":
				if !upgraded {
					reply("250-fake\r\n250 STARTTLS")
				} else {
					reply("250-fake\r\n250 AUTH PLAIN")
				}
			case "STARTTLS":
				reply("220 Ready to start TLS")
				tlsConn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}})
				if err := tlsConn.Handshake(); err != nil {
					return
				}
				conn = tlsConn
				r = bufio.NewReader(conn)
				upgraded = true
			case "AUTH":
				raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
				f.auth = string(raw)
				reply("235 ok")
			case "MAIL":
				f.from = line
				reply("250 ok")
			case "RCPT":
				f.to = append(f.to, line)
				reply("250 ok")
			case "DATA":
				reply("354 go on")
				var data strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					data.WriteString(l)
				}
				f.data = data.String()
				reply("250 queued")
			case "QUIT":
				// Hangs up without a goodbye, as some servers do: the mail
				// was taken all the same.
				return
			default:
				reply("502 unknown")
			}
		}
	}()
	return f, ln.Addr().(*net.TCPAddr).Port
}

func TestProtonBridgeIMAPStartTLSAndSelfSignedCert(t *testing.T) {
	cert := selfSignedCert(t)
	port := serveFakeStartTLSIMAP(t, cert, "alice@proton.me", "bridge-pass")

	application := &app.Application{}
	application.Config.App.AllowPrivateHosts = true
	syncer := New(application) // RootCAs intentionally nil to verify self-signed cert acceptance.

	if err := syncer.Verify(context.Background(), constant.ProviderProton, "127.0.0.1", port, "alice@proton.me", "bridge-pass"); err != nil {
		t.Fatalf("proton STARTTLS verify failed: %v", err)
	}
}

func TestNonProtonRejectsSelfSignedCert(t *testing.T) {
	cert := selfSignedCert(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("* OK fake\r\n"))
	}()

	application := &app.Application{}
	application.Config.App.AllowPrivateHosts = true
	syncer := New(application) // RootCAs nil: system roots must reject self-signed cert.

	port := ln.Addr().(*net.TCPAddr).Port
	if err := syncer.Verify(context.Background(), constant.ProviderIMAP, "127.0.0.1", port, "u@example.com", "pw"); err == nil {
		t.Fatal("expected non-proton provider to reject self-signed certificate")
	}
}

func TestProtonBridgeSMTPStartTLSAndSelfSignedCert(t *testing.T) {
	cert := selfSignedCert(t)
	smtpServer, port := serveFakeStartTLSSMTP(t, cert)

	box, _ := lib.NewSecretBox("0123456789abcdef0123456789abcdef")
	application := &app.Application{Secrets: box}
	application.Config.App.AllowPrivateHosts = true
	syncer := New(application) // RootCAs intentionally nil.

	account := models.EmailAccount{
		Provider: constant.ProviderProton,
		Email:    "alice@proton.me",
		Username: "alice@proton.me",
		SMTPHost: "127.0.0.1",
		SMTPPort: port,
		Password: box.Seal("bridge-pass"),
	}

	if err := syncer.Compose(context.Background(), account, []string{"bob@example.com"}, nil, "Hi", "Hello from Proton Bridge", "", nil); err != nil {
		t.Fatalf("proton STARTTLS send failed: %v", err)
	}
	<-smtpServer.done
	if smtpServer.auth != "\x00alice@proton.me\x00bridge-pass" {
		t.Fatalf("unexpected auth: %q", smtpServer.auth)
	}
	if smtpServer.from != "MAIL FROM:<alice@proton.me>" {
		t.Fatalf("unexpected from: %q", smtpServer.from)
	}
}
