package sshx

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"golang.org/x/crypto/ssh"

	"moor/model"
)

// HostKeyStatus TOFU anahtar doğrulama sonucunu belirtir.
type HostKeyStatus int

const (
	HostKeyMatch HostKeyStatus = iota
	HostKeyNew
	HostKeyMismatch
)

// HostKeyCheckResult sunucu anahtarı doğrulama sonucudur.
type HostKeyCheckResult struct {
	Status      HostKeyStatus
	KeyType     string
	Fingerprint string
}

// HostKeyMismatchError kayıtlı parmak izi ile sunucudan gelen uyuşmadığında döner.
type HostKeyMismatchError struct {
	Host     string
	Port     int
	Expected string
	Actual   string
}

func (e *HostKeyMismatchError) Error() string {
	return fmt.Sprintf(
		"UYARI: %s:%d sunucu anahtarı değişmiş! (beklenen: %s, gelen: %s)",
		e.Host, e.Port, e.Expected, e.Actual,
	)
}

var errHostKeyCaptured = errors.New("host key captured")

// FetchHostKey sunucuya SSH el sıkışması başlatıp genel anahtarın türünü ve
// SHA256 parmak izini döndürür (kimlik doğrulama yapmaz).
func FetchHostKey(host string, port int, timeout time.Duration) (keyType, fingerprint string, err error) {
	if port <= 0 {
		port = 22
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	var gotType, gotFP string
	cfg := &ssh.ClientConfig{
		User: "moor-probe",
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			gotType = key.Type()
			gotFP = ssh.FingerprintSHA256(key)
			return errHostKeyCaptured
		},
		Timeout: timeout,
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, dialErr := ssh.Dial("tcp", addr, cfg)
	if conn != nil {
		_ = conn.Close()
	}
	if gotFP != "" {
		return gotType, gotFP, nil
	}
	return "", "", dialErr
}

// VerifyHostKeyTOFU sunucunun mevcut anahtarını [model.Server.HostKeyFingerprint] ile karşılaştırır.
// İlk bağlantıda (kayıtlı parmak izi yoksa) HostKeyNew döner.
// Uyuşmazlıkta HostKeyMismatch + *HostKeyMismatchError döner.
func VerifyHostKeyTOFU(s *model.Server, timeout time.Duration) (HostKeyCheckResult, error) {
	keyType, fp, err := FetchHostKey(s.Host, s.Port, timeout)
	if err != nil {
		return HostKeyCheckResult{}, err
	}
	if s.HostKeyFingerprint == "" {
		return HostKeyCheckResult{
			Status:      HostKeyNew,
			KeyType:     keyType,
			Fingerprint: fp,
		}, nil
	}
	if s.HostKeyFingerprint != fp {
		return HostKeyCheckResult{
			Status:      HostKeyMismatch,
			KeyType:     keyType,
			Fingerprint: fp,
		}, &HostKeyMismatchError{
			Host:     s.Host,
			Port:     s.Port,
			Expected: s.HostKeyFingerprint,
			Actual:   fp,
		}
	}
	return HostKeyCheckResult{
		Status:      HostKeyMatch,
		KeyType:     keyType,
		Fingerprint: fp,
	}, nil
}
