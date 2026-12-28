package ftp

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newFakeFTPS serves content over FTPS. The control and the data connections
// must both be encrypted, as real servers require after PROT P.
func newFakeFTPS(t *testing.T, implicit bool, content []byte) Config {
	t.Helper()

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(3),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		Subject:      pkix.Name{CommonName: "test-ftps"},
	}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}

	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: priv}},
		MinVersion:   tls.VersionTLS12,
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // test listener
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			if implicit {
				c = tls.Server(c, tlsCfg)
			}

			go serveFTPS(c, tlsCfg, content)
		}
	}()

	mode := "explicit"
	if implicit {
		mode = "implicit"
	}

	addr, _ := ln.Addr().(*net.TCPAddr)

	return Config{
		Host: "127.0.0.1", Port: addr.Port, Username: "u", Password: "p", RemoteFilePath: "/log",
		TLSMode: mode, ConnectTimeout: 2 * time.Second, KnownHostsPath: filepath.Join(t.TempDir(), "certs"),
	}
}

func serveFTPS(c net.Conn, tlsCfg *tls.Config, content []byte) {
	defer func() { _ = c.Close() }()

	reply := func(s string) { _, _ = fmt.Fprintf(c, "%s\r\n", s) }
	// One byte at a time: a buffer could swallow the start of the handshake.
	command := func() (string, bool) {
		var line []byte

		b := make([]byte, 1)
		for {
			if _, err := io.ReadFull(c, b); err != nil {
				return "", false
			}

			if b[0] == '\n' {
				return strings.TrimSpace(string(line)), true
			}

			line = append(line, b[0])
		}
	}

	var data net.Listener

	reply("220 ready")

	for {
		line, ok := command()
		if !ok {
			return
		}

		switch verb, _, _ := strings.Cut(line, " "); strings.ToUpper(verb) {
		case "AUTH":
			reply("234 go")

			c = tls.Server(c, tlsCfg)
		case "USER":
			reply("331 password")
		case "PASS":
			reply("230 ok")
		case "TYPE", "OPTS", "PBSZ", "PROT":
			reply("200 ok")
		case "SIZE":
			reply(fmt.Sprintf("213 %d", len(content)))
		case "EPSV":
			var err error
			if data, err = net.Listen("tcp", "127.0.0.1:0"); err != nil { //nolint:noctx // test listener
				return
			}

			_, port, _ := net.SplitHostPort(data.Addr().String())
			reply("229 Entering Extended Passive Mode (|||" + port + "|)")
		case "RETR":
			reply("150 opening")

			d, err := data.Accept()
			if err != nil {
				return
			}

			d = tls.Server(d, tlsCfg)
			_, _ = d.Write(content)
			_ = d.Close()
			_ = data.Close()

			reply("226 done")
		case "QUIT":
			return
		default:
			reply("502 not implemented")
		}
	}
}

func TestFTPSDownload(t *testing.T) {
	content := numberedLines(5000)

	for _, implicit := range []bool{false, true} {
		cfg := newFakeFTPS(t, implicit, content)

		_, err := connect(context.Background(), cfg)

		unknown, ok := errors.AsType[*CertUnknownError](err)
		if !ok {
			t.Fatalf("%s: err = %v, want *CertUnknownError", cfg.TLSMode, err)
		}

		if err := WriteCertTrust(cfg.KnownHostsPath, unknown.Line); err != nil {
			t.Fatal(err)
		}

		client, err := connect(context.Background(), cfg)
		if err != nil {
			t.Fatalf("%s: %v", cfg.TLSMode, err)
		}

		resp, err := client.Retr(cfg.RemoteFilePath)
		if err != nil {
			t.Fatalf("%s: %v", cfg.TLSMode, err)
		}

		got, err := io.ReadAll(resp)
		if err != nil || !bytes.Equal(got, content) {
			t.Errorf("%s: got %d of %d bytes, err = %v", cfg.TLSMode, len(got), len(content), err)
		}

		if err := resp.Close(); err != nil {
			t.Errorf("%s: close: %v", cfg.TLSMode, err)
		}

		_ = client.Quit()
	}
}
