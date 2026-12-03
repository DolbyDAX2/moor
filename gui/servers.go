package gui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"moor/model"
	"moor/sshcfg"
	"moor/sshx"
)

// ServerView frontend'e döndürülen, hesaplanmış alanları da içeren sunucu görünümü.
type ServerView struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Host         string   `json:"host"`
	Port         int      `json:"port"`
	User         string   `json:"user"`
	AuthType     string   `json:"authType"`
	KeyPath      string   `json:"keyPath"`
	HasPassword  bool     `json:"hasPassword"`
	ExtraSSHArgs string   `json:"extraSSHArgs"`
	Notes        string   `json:"notes"`
	Tags         []string `json:"tags"`
	SSHCommand   string   `json:"sshCommand"`
	DisplayHost  string   `json:"displayHost"`
	Target       string   `json:"target"`
	AuthLabel    string   `json:"authLabel"`
	Healthy      bool     `json:"healthy"`
	LatencyMs    int64    `json:"latencyMs"`
	HealthKnown  bool     `json:"healthKnown"`
}

// ServerInput ekleme/düzenleme formundan gelen girdi.
type ServerInput struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Host         string   `json:"host"`
	Port         int      `json:"port"`
	User         string   `json:"user"`
	AuthType     string   `json:"authType"`
	KeyPath      string   `json:"keyPath"`
	Password     string   `json:"password"`
	ExtraSSHArgs string   `json:"extraSSHArgs"`
	Notes        string   `json:"notes"`
	Tags         []string `json:"tags"`
}

func (a *App) toView(s *model.Server) ServerView {
	a.mu.Lock()
	h, ok := a.health[s.ID]
	a.mu.Unlock()
	v := ServerView{
		ID:           s.ID,
		Name:         s.Name,
		Host:         s.Host,
		Port:         s.Port,
		User:         s.EffectiveUser(),
		AuthType:     string(s.AuthType),
		KeyPath:      s.KeyPath,
		HasPassword:  s.Password != "",
		ExtraSSHArgs: s.ExtraSSHArgs,
		Notes:        s.Notes,
		Tags:         s.Tags,
		SSHCommand:   sshx.SSHCommandLine(s),
		DisplayHost:  s.DisplayHost(),
		Target:       s.Target(),
		AuthLabel:    s.AuthLabel(),
	}
	if ok {
		v.HealthKnown = true
		v.Healthy = h.ok
		v.LatencyMs = h.lat.Milliseconds()
	}
	return v
}

// Servers tüm sunucuları (sağlık bilgisiyle) döndürür.
func (a *App) Servers() []ServerView {
	list := a.st.List()
	out := make([]ServerView, 0, len(list))
	for _, s := range list {
		out = append(out, a.toView(s))
	}
	return out
}

// SaveServer id boşsa ekler, doluysa günceller.
func (a *App) SaveServer(in ServerInput) error {
	logJS("SaveServer girdi: name=" + in.Name + " host=" + in.Host + " port=" + fmt.Sprint(in.Port) + " auth=" + in.AuthType + " id=" + in.ID)
	err := a.saveServer(in)
	if err != nil {
		logJS("SaveServer HATA: " + err.Error())
	} else {
		logJS("SaveServer tamam")
	}
	return err
}

func (a *App) saveServer(in ServerInput) error {
	sv := &model.Server{
		ID:           strings.TrimSpace(in.ID),
		Name:         strings.TrimSpace(in.Name),
		Host:         strings.TrimSpace(in.Host),
		Port:         in.Port,
		User:         strings.TrimSpace(in.User),
		KeyPath:      strings.TrimSpace(in.KeyPath),
		Password:     in.Password,
		ExtraSSHArgs: strings.TrimSpace(in.ExtraSSHArgs),
		Notes:        strings.TrimSpace(in.Notes),
		Tags:         cleanTags(in.Tags),
	}
	switch strings.ToLower(strings.TrimSpace(in.AuthType)) {
	case "key":
		sv.AuthType = model.AuthKey
	case "password":
		sv.AuthType = model.AuthPassword
	default:
		sv.AuthType = "" // Normalize belirler
	}
	sv.Normalize()
	if err := sv.Validate(); err != nil {
		return err
	}
	if in.ID == "" {
		a.st.Add(sv)
	} else {
		// Formda yer almayan senkron alanlarını mevcut kayıttan devral
		// (anahtar içeriği silinmesin).
		if old := a.st.FindByID(in.ID); old != nil {
			sv.KeyContent = old.KeyContent
			sv.KeyPassphrase = old.KeyPassphrase
			sv.HostKeyFingerprint = old.HostKeyFingerprint
		}
		a.st.Update(sv)
	}
	return a.st.Save()
}

// DeleteServer kimliğe göre siler.
func (a *App) DeleteServer(id string) error {
	a.st.Remove(id)
	a.mu.Lock()
	delete(a.health, id)
	a.mu.Unlock()
	return a.st.Save()
}

// ImportSSHConfig ~/.ssh/config'ten içe aktarır; kaç tane eklendiğini döndürür.
func (a *App) ImportSSHConfig() int {
	home, _ := os.UserHomeDir()
	entries, err := sshcfg.ParseFile(filepath.Join(home, ".ssh", "config"))
	if err != nil {
		return 0
	}
	added := 0
	for _, sv := range sshcfg.ToServers(entries) {
		if _, i := a.st.FindByName(sv.Name); i >= 0 {
			continue
		}
		a.st.Add(sv)
		added++
	}
	if added > 0 {
		_ = a.st.Save()
	}
	return added
}

// JSONImportResult JSON içe aktarma sonucu.
type JSONImportResult struct {
	Added   int `json:"added"`
	Skipped int `json:"skipped"`
}

// ImportJSON bir yedek/metin dosyasındaki sunucuları ekler (aynı adlılar atlanır).
func (a *App) ImportJSON(text string) (JSONImportResult, error) {
	var in []*model.Server
	if err := json.Unmarshal([]byte(text), &in); err != nil {
		return JSONImportResult{}, fmt.Errorf("geçersiz JSON: %v", err)
	}
	res := JSONImportResult{}
	for _, sv := range in {
		sv.Normalize()
		if err := sv.Validate(); err != nil {
			continue
		}
		if _, i := a.st.FindByName(sv.Name); i >= 0 {
			res.Skipped++
			continue
		}
		a.st.Add(sv)
		res.Added++
	}
	if res.Added > 0 {
		if err := a.st.Save(); err != nil {
			return res, err
		}
	}
	return res, nil
}

// ExportJSON tüm sunucuların JSON metnini döndürür (yedek/aktarım için).
func (a *App) ExportJSON() string {
	data, err := json.MarshalIndent(a.st.List(), "", "  ")
	if err != nil {
		return "[]"
	}
	return string(data)
}

// GetServer düzenleme formu için tüm alanları (şifre dahil) döndürür.
func (a *App) GetServer(id string) ServerInput {
	s := a.st.FindByID(id)
	if s == nil {
		return ServerInput{}
	}
	return ServerInput{
		ID:           s.ID,
		Name:         s.Name,
		Host:         s.Host,
		Port:         s.Port,
		User:         s.User,
		AuthType:     string(s.AuthType),
		KeyPath:      s.KeyPath,
		Password:     s.Password,
		ExtraSSHArgs: s.ExtraSSHArgs,
		Notes:        s.Notes,
		Tags:         s.Tags,
	}
}

// OpenInTerminal sistem terminalinde (Konsole/x-terminal-emulator) ssh başlatır.
func (a *App) OpenInTerminal(id string) error {
	s := a.st.FindByID(id)
	if s == nil {
		return os.ErrNotExist
	}
	return openTerminal(sshx.SSHCommandLine(s))
}

func cleanTags(in []string) []string {
	var out []string
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}
