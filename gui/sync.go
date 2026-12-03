package gui

import (
	"fmt"
	"strings"

	"moor/syncx"
)

// AccountView hesabın istemci tarafındaki durumu.
type AccountView struct {
	LoggedIn         bool   `json:"loggedIn"`
	Username         string `json:"username"`
	ServerURL        string `json:"serverUrl"`
	DefaultServerURL string `json:"defaultServerUrl"`
	LastSyncVersion  int64  `json:"lastSyncVersion"`
	LastSyncAt       string `json:"lastSyncAt"`
}

// SyncResult senkron turunun sonucu (frontend bildirimi için).
type SyncResult struct {
	OK          bool   `json:"ok"`
	Message     string `json:"message"`
	Version     int64  `json:"version"`
	LocalOnly   int    `json:"localOnly"`
	RemoteOnly  int    `json:"remoteOnly"`
	ChangedBoth int    `json:"changedBoth"`
}

func loadCreds() *syncx.Credentials {
	c, err := syncx.LoadCredentials()
	if err != nil {
		return &syncx.Credentials{}
	}
	return c
}

// AccountInfo senkron hesabının güncel durumunu döndürür.
func (a *App) AccountInfo() AccountView {
	c := loadCreds()
	v := AccountView{
		LoggedIn:         c.LoggedIn(),
		Username:         c.Username,
		ServerURL:        c.ServerURL,
		DefaultServerURL: syncx.DefaultBaseURL,
		LastSyncVersion:  c.LastSyncVersion,
	}
	if !c.LastSyncAt.IsZero() {
		v.LastSyncAt = c.LastSyncAt.Format("02/01/2006 15:04")
	}
	return v
}

// Login senkron hesabına giriş yapar (kayıtlı değilse hata döner).
func (a *App) Login(urlStr, username, password string) error {
	c, err := syncx.NewClient(urlStr)
	if err != nil {
		return err
	}
	if err := c.Login(username, password); err != nil {
		return err
	}
	creds := loadCreds()
	creds.ServerURL = strings.TrimRight(strings.TrimSpace(urlStr), "/")
	creds.Username = username
	creds.Token = c.Token()
	if err := creds.Save(); err != nil {
		return err
	}
	return nil
}

// Register yeni senkron hesabı oluşturur ve giriş yapar.
func (a *App) Register(urlStr, username, password string) error {
	c, err := syncx.NewClient(urlStr)
	if err != nil {
		return err
	}
	if err := c.Register(username, password); err != nil {
		return err
	}
	creds := loadCreds()
	creds.ServerURL = strings.TrimRight(strings.TrimSpace(urlStr), "/")
	creds.Username = username
	creds.Token = c.Token()
	if err := creds.Save(); err != nil {
		return err
	}
	return nil
}

// Logout senkron oturumunu kapatır.
func (a *App) Logout() error {
	c := loadCreds()
	if !c.LoggedIn() {
		return nil
	}
	if cl, err := syncx.NewClient(c.ServerURL); err == nil {
		cl.SetToken(c.Token)
		_ = cl.Logout()
	}
	c.Token = ""
	c.LastSyncVersion = 0
	return c.Save()
}

// ChangePassword senkron hesabının şifresini değiştirir (mevcut oturum
// korunur, diğer cihazlardaki oturumlar kapanır).
func (a *App) ChangePassword(oldPassword, newPassword string) error {
	c := loadCreds()
	if !c.LoggedIn() {
		return fmt.Errorf("önce giriş yapmalısınız")
	}
	cl, err := syncx.NewClient(c.ServerURL)
	if err != nil {
		return err
	}
	cl.SetToken(c.Token)
	return cl.ChangePassword(oldPassword, newPassword)
}

// DeleteAccount hesabı ve senkron verisini sunucudan tamamen siler.
func (a *App) DeleteAccount() error {
	c := loadCreds()
	if !c.LoggedIn() {
		return fmt.Errorf("önce giriş yapmalısınız")
	}
	cl, err := syncx.NewClient(c.ServerURL)
	if err != nil {
		return err
	}
	cl.SetToken(c.Token)
	if err := cl.DeleteAccount(); err != nil {
		return err
	}
	c.Token = ""
	c.LastSyncVersion = 0
	return c.Save()
}

// SyncNow tam bir senkronizasyon turu yapar ve depoyu günceller.
func (a *App) SyncNow() SyncResult {
	c := loadCreds()
	if !c.LoggedIn() {
		return SyncResult{OK: false, Message: "önce giriş yapmalısınız"}
	}
	cl, err := syncx.NewClient(c.ServerURL)
	if err != nil {
		return SyncResult{OK: false, Message: "geçersiz API adresi"}
	}
	cl.SetToken(c.Token)

	merged, sum, err := syncx.SyncStore(cl, a.st.ListAll(), c.LastSyncVersion)
	if err != nil {
		return SyncResult{OK: false, Message: err.Error()}
	}
	a.st.ReplaceAll(merged)
	if err := a.st.Save(); err != nil {
		return SyncResult{OK: false, Message: "kaydedilemedi: " + err.Error()}
	}
	c.LastSyncVersion = sum.Version
	c.LastSyncAt = sum.At
	if err := c.Save(); err != nil {
		return SyncResult{OK: false, Message: "kimlik kaydedilemedi"}
	}
	msg := fmt.Sprintf("senkron tamam (sürüm %d)", sum.Version)
	if sum.LocalOnly > 0 || sum.RemoteOnly > 0 || sum.ChangedBoth > 0 {
		msg = fmt.Sprintf("senkron tamam: yerel %d, uzak %d, çakışma %d",
			sum.LocalOnly, sum.RemoteOnly, sum.ChangedBoth)
	}
	return SyncResult{OK: true, Message: msg, Version: sum.Version,
		LocalOnly: sum.LocalOnly, RemoteOnly: sum.RemoteOnly, ChangedBoth: sum.ChangedBoth}
}
