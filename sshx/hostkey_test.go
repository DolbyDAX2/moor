package sshx

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"moor/model"
)

func startFakeSSHServer(t *testing.T) (host string, port int, fp string, stop func()) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(nc net.Conn) {
				defer nc.Close()
				_, _, _, _ = ssh.NewServerConn(nc, cfg)
			}(c)
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", addr.Port, ssh.FingerprintSHA256(signer.PublicKey()), func() {
		_ = ln.Close()
		<-done
	}
}

func TestVerifyHostKeyTOFU(t *testing.T) {
	host, port, wantFP, stop := startFakeSSHServer(t)
	defer stop()

	// 1. Ilk baglanti -> HostKeyNew
	s := &model.Server{Name: "test", Host: host, Port: port}
	res, err := VerifyHostKeyTOFU(s, 3*time.Second)
	if err != nil {
		t.Fatalf("ilk dogrulama hatasi: %v", err)
	}
	if res.Status != HostKeyNew || res.Fingerprint != wantFP {
		t.Fatalf("beklenen HostKeyNew (%s), gelen: %+v", wantFP, res)
	}

	// 2. Kayitli parmak izi eslesirse -> HostKeyMatch
	s.HostKeyFingerprint = wantFP
	res, err = VerifyHostKeyTOFU(s, 3*time.Second)
	if err != nil {
		t.Fatalf("eslesme hatasi: %v", err)
	}
	if res.Status != HostKeyMatch {
		t.Fatalf("beklenen HostKeyMatch, gelen: %+v", res)
	}

	// 3. Farkli parmak izi -> HostKeyMismatch + HostKeyMismatchError
	s.HostKeyFingerprint = "SHA256:wrongfingerprint"
	res, err = VerifyHostKeyTOFU(s, 3*time.Second)
	var mm *HostKeyMismatchError
	if !errors.As(err, &mm) {
		t.Fatalf("HostKeyMismatchError bekleniyordu, gelen: %v", err)
	}
	if res.Status != HostKeyMismatch || mm.Actual != wantFP {
		t.Fatalf("uyusmazlik sonucu hatali: res=%+v err=%v", res, mm)
	}
	_ = strconv.Itoa(port)
}
