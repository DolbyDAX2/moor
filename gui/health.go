package gui

import (
	"strings"
	"sync"
	"time"

	"moor/model"
	"moor/sshx"
)

type healthEntry struct {
	ok    bool
	lat   time.Duration
	known bool
}

// PingSummary ping sonuç özeti.
type PingSummary struct {
	Online int `json:"online"`
	Total  int `json:"total"`
}

// PingAll tüm sunuculara paralel TCP sağlık kontrolü yapar (senkron bekler).
func (a *App) PingAll() PingSummary {
	servers := a.st.List()
	var wg sync.WaitGroup
	for _, s := range servers {
		wg.Add(1)
		go func(s *model.Server) {
			defer wg.Done()
			dur, err := sshx.TCPCheck(s.Host, s.Port, 4*time.Second)
			a.mu.Lock()
			if err != nil {
				a.health[s.ID] = healthEntry{ok: false, known: true}
			} else {
				a.health[s.ID] = healthEntry{ok: true, lat: dur, known: true}
			}
			a.mu.Unlock()
		}(s)
	}
	wg.Wait()
	sum := PingSummary{Total: len(servers)}
	for _, s := range servers {
		a.mu.Lock()
		h := a.health[s.ID]
		a.mu.Unlock()
		if h.known && h.ok {
			sum.Online++
		}
	}
	return sum
}

// SSHTestResult SSH test sonucu.
type SSHTestResult struct {
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// TestSSH gerçek bir SSH oturum denemesi yapar (anahtar/şifre doğrulaması).
func (a *App) TestSSH(id string) SSHTestResult {
	s := a.st.FindByID(id)
	if s == nil {
		return SSHTestResult{Detail: "sunucu bulunamadı"}
	}
	res := sshx.SSHAuthCheck(s, 15*time.Second)
	if res.Err != nil {
		detail := strings.TrimSpace(res.Stderr)
		if detail == "" {
			detail = res.Err.Error()
		}
		return SSHTestResult{Detail: detail}
	}
	return SSHTestResult{OK: true, Detail: "SSH oturumu kuruldu"}
}
