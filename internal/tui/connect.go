package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"gleet/internal/config"
)

// ConnectRequestedMsg is emitted when the user submits the connection form.
type ConnectRequestedMsg struct {
	Profile config.Profile
	Secret  string
	Save    bool
}

type connectField int

const (
	fieldSavedProfile connectField = iota
	fieldName
	fieldHost
	fieldESVersion
	fieldTLSMode
	fieldCAPath
	fieldCertPath
	fieldKeyPath
	fieldAuthType
	fieldUsername
	fieldSecret
	fieldSaveToggle
	fieldSubmit
	fieldCount
)

var (
	esVersions = []config.ESVersion{config.ESVersion8, config.ESVersion9}
	tlsModes   = []config.TLSMode{config.TLSModeSystem, config.TLSModeCustomCA, config.TLSModeMTLS, config.TLSModeInsecure}
	authTypes  = []config.AuthType{config.AuthNone, config.AuthBearer, config.AuthAPIKey, config.AuthBasic}
)

// ConnectModel manages the Elasticsearch connection and profile selection screen.
type ConnectModel struct {
	theme    Theme
	store    *config.Store
	profiles []config.Profile
	profIdx  int // -1 means new profile

	focus      connectField
	versionIdx int
	tlsIdx     int
	authIdx    int
	save       bool

	nameInput     textinput.Model
	hostInput     textinput.Model
	caInput       textinput.Model
	certInput     textinput.Model
	keyInput      textinput.Model
	userInput     textinput.Model
	secretInput   textinput.Model
	statusMessage string
	errMessage    string
	connecting    bool
}

// NewConnectModel initializes the connection screen and loads saved profiles.
func NewConnectModel(theme Theme, store *config.Store) ConnectModel {
	m := ConnectModel{
		theme:       theme,
		store:       store,
		profIdx:     -1,
		focus:       fieldHost,
		save:        true,
		nameInput:   newInput("local-docker", false),
		hostInput:   newInput("http://localhost:9200", false),
		caInput:     newInput("/path/to/ca.crt", false),
		certInput:   newInput("/path/to/client.crt", false),
		keyInput:    newInput("/path/to/client.key", false),
		userInput:   newInput("elastic", false),
		secretInput: newInput("token, api key, password, or env:VAR", true),
	}

	if store != nil {
		if profiles, err := store.List(); err == nil && len(profiles) > 0 {
			m.profiles = profiles
			m.profIdx = 0
			m.focus = fieldSavedProfile
			m.loadProfile(profiles[0])
		}
	}
	m.syncFocus()
	return m
}

func newInput(placeholder string, secret bool) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.CharLimit = 256
	ti.Width = 44
	if secret {
		ti.EchoMode = textinput.EchoPassword
		ti.EchoCharacter = '*'
	}
	return ti
}

// SetError displays a connection or validation error on the form.
func (m *ConnectModel) SetError(msg string) {
	m.connecting = false
	m.errMessage = msg
}

// SetConnecting toggles the connecting indicator.
func (m *ConnectModel) SetConnecting(v bool) {
	m.connecting = v
	if v {
		m.errMessage = ""
		m.statusMessage = "Connecting to Elasticsearch..."
	} else {
		m.statusMessage = ""
	}
}

func (m *ConnectModel) loadProfile(p config.Profile) {
	m.nameInput.SetValue(p.Name)
	m.hostInput.SetValue(p.Host)
	m.caInput.SetValue(p.TLS.CAPath)
	m.certInput.SetValue(p.TLS.CertPath)
	m.keyInput.SetValue(p.TLS.KeyPath)
	m.userInput.SetValue(p.Auth.Username)

	m.versionIdx = indexOf(esVersions, p.ESVersion)
	m.tlsIdx = indexOf(tlsModes, p.TLS.Mode)
	m.authIdx = indexOf(authTypes, p.Auth.Type)

	if strings.HasPrefix(p.Auth.SecretRef, "env:") {
		m.secretInput.SetValue(p.Auth.SecretRef)
	} else if m.store != nil {
		if sec, err := m.store.ResolveProfileSecret(p); err == nil {
			m.secretInput.SetValue(sec)
		} else {
			m.secretInput.SetValue("")
		}
	}
}

func (m *ConnectModel) resetNewProfile() {
	m.profIdx = -1
	m.nameInput.SetValue("")
	m.hostInput.SetValue("http://localhost:9200")
	m.caInput.SetValue("")
	m.certInput.SetValue("")
	m.keyInput.SetValue("")
	m.userInput.SetValue("")
	m.secretInput.SetValue("")
	m.versionIdx = 0
	m.tlsIdx = 0
	m.authIdx = 0
}

// Update handles keyboard navigation and form submission.
func (m ConnectModel) Update(msg tea.Msg) (ConnectModel, tea.Cmd) {
	if m.connecting {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "tab", "down":
			m.moveFocus(1)
			return m, nil
		case "shift+tab", "up":
			m.moveFocus(-1)
			return m, nil
		case "left":
			if m.cycleSelector(-1) {
				return m, nil
			}
		case "right", " ":
			if m.cycleSelector(1) {
				return m, nil
			}
		case "enter":
			if m.focus == fieldSubmit || m.focus == fieldSavedProfile {
				return m.submit()
			}
			m.moveFocus(1)
			return m, nil
		case "ctrl+s":
			return m.submit()
		}
	}

	var cmd tea.Cmd
	switch m.focus {
	case fieldName:
		m.nameInput, cmd = m.nameInput.Update(msg)
	case fieldHost:
		m.hostInput, cmd = m.hostInput.Update(msg)
	case fieldCAPath:
		m.caInput, cmd = m.caInput.Update(msg)
	case fieldCertPath:
		m.certInput, cmd = m.certInput.Update(msg)
	case fieldKeyPath:
		m.keyInput, cmd = m.keyInput.Update(msg)
	case fieldUsername:
		m.userInput, cmd = m.userInput.Update(msg)
	case fieldSecret:
		m.secretInput, cmd = m.secretInput.Update(msg)
	}
	return m, cmd
}

func (m *ConnectModel) cycleSelector(delta int) bool {
	switch m.focus {
	case fieldSavedProfile:
		total := len(m.profiles) + 1 // +1 for "<New profile>"
		next := (m.profIdx + 1 + delta + total) % total
		if next == 0 {
			m.resetNewProfile()
		} else {
			m.profIdx = next - 1
			m.loadProfile(m.profiles[m.profIdx])
		}
		return true
	case fieldESVersion:
		m.versionIdx = (m.versionIdx + delta + len(esVersions)) % len(esVersions)
		return true
	case fieldTLSMode:
		m.tlsIdx = (m.tlsIdx + delta + len(tlsModes)) % len(tlsModes)
		return true
	case fieldAuthType:
		m.authIdx = (m.authIdx + delta + len(authTypes)) % len(authTypes)
		return true
	case fieldSaveToggle:
		m.save = !m.save
		return true
	default:
		return false
	}
}

func (m *ConnectModel) moveFocus(delta int) {
	for i := 0; i < int(fieldCount); i++ {
		m.focus = connectField((int(m.focus) + delta + int(fieldCount)) % int(fieldCount))
		if m.isFieldVisible(m.focus) {
			break
		}
	}
	m.syncFocus()
}

func (m ConnectModel) isFieldVisible(f connectField) bool {
	tlsMode := tlsModes[m.tlsIdx]
	authType := authTypes[m.authIdx]
	switch f {
	case fieldCAPath:
		return tlsMode == config.TLSModeCustomCA || tlsMode == config.TLSModeMTLS
	case fieldCertPath, fieldKeyPath:
		return tlsMode == config.TLSModeMTLS
	case fieldUsername:
		return authType == config.AuthBasic
	case fieldSecret:
		return authType != config.AuthNone
	default:
		return true
	}
}

func (m *ConnectModel) syncFocus() {
	inputs := []*textinput.Model{
		&m.nameInput, &m.hostInput, &m.caInput, &m.certInput,
		&m.keyInput, &m.userInput, &m.secretInput,
	}
	for _, in := range inputs {
		in.Blur()
	}
	switch m.focus {
	case fieldName:
		m.nameInput.Focus()
	case fieldHost:
		m.hostInput.Focus()
	case fieldCAPath:
		m.caInput.Focus()
	case fieldCertPath:
		m.certInput.Focus()
	case fieldKeyPath:
		m.keyInput.Focus()
	case fieldUsername:
		m.userInput.Focus()
	case fieldSecret:
		m.secretInput.Focus()
	}
}

func (m ConnectModel) submit() (ConnectModel, tea.Cmd) {
	secretVal := strings.TrimSpace(m.secretInput.Value())
	auth := config.AuthConfig{
		Type:     authTypes[m.authIdx],
		Username: strings.TrimSpace(m.userInput.Value()),
	}
	if strings.HasPrefix(secretVal, "env:") {
		auth.SecretRef = secretVal
		secretVal = ""
	}

	profile := config.Profile{
		Name:      strings.TrimSpace(m.nameInput.Value()),
		Host:      strings.TrimSpace(m.hostInput.Value()),
		ESVersion: esVersions[m.versionIdx],
		TLS: config.TLSConfig{
			Mode:     tlsModes[m.tlsIdx],
			CAPath:   strings.TrimSpace(m.caInput.Value()),
			CertPath: strings.TrimSpace(m.certInput.Value()),
			KeyPath:  strings.TrimSpace(m.keyInput.Value()),
		},
		Auth: auth,
	}
	profile.ApplyDefaults()
	if err := profile.Validate(); err != nil {
		m.errMessage = err.Error()
		return m, nil
	}

	m.SetConnecting(true)
	save := m.save
	return m, func() tea.Msg {
		return ConnectRequestedMsg{
			Profile: profile,
			Secret:  secretVal,
			Save:    save,
		}
	}
}

// View renders the connection form.
func (m ConnectModel) View() string {
	var b strings.Builder

	b.WriteString(m.theme.Header.Render("GLEET // Elasticsearch Fleet TUI"))
	b.WriteString("\n\n")

	profileLabel := "<New profile>"
	if m.profIdx >= 0 && m.profIdx < len(m.profiles) {
		profileLabel = fmt.Sprintf("%s (%s)", m.profiles[m.profIdx].Name, m.profiles[m.profIdx].ESVersion)
	}
	b.WriteString(m.renderRow(fieldSavedProfile, "Saved Profile", fmt.Sprintf("< %s >", profileLabel)))
	b.WriteString(m.renderRow(fieldName, "Profile Name", m.nameInput.View()))
	b.WriteString(m.renderRow(fieldHost, "Host URL", m.hostInput.View()))
	b.WriteString(m.renderRow(fieldESVersion, "ES Version", fmt.Sprintf("< %s >", esVersions[m.versionIdx])))
	b.WriteString(m.renderRow(fieldTLSMode, "TLS Mode", fmt.Sprintf("< %s >", tlsModes[m.tlsIdx])))

	if m.isFieldVisible(fieldCAPath) {
		b.WriteString(m.renderRow(fieldCAPath, "CA Cert Path", m.caInput.View()))
	}
	if m.isFieldVisible(fieldCertPath) {
		b.WriteString(m.renderRow(fieldCertPath, "Client Cert", m.certInput.View()))
		b.WriteString(m.renderRow(fieldKeyPath, "Client Key", m.keyInput.View()))
	}

	b.WriteString(m.renderRow(fieldAuthType, "Auth Type", fmt.Sprintf("< %s >", authTypes[m.authIdx])))
	if m.isFieldVisible(fieldUsername) {
		b.WriteString(m.renderRow(fieldUsername, "Username", m.userInput.View()))
	}
	if m.isFieldVisible(fieldSecret) {
		b.WriteString(m.renderRow(fieldSecret, "Secret / Ref", m.secretInput.View()))
	}

	saveCheck := "[ ] Save profile (secret in OS keyring)"
	if m.save {
		saveCheck = "[x] Save profile (secret in OS keyring)"
	}
	b.WriteString(m.renderRow(fieldSaveToggle, "Persistence", saveCheck))

	submitBtn := "[ Connect ]"
	if m.focus == fieldSubmit {
		submitBtn = m.theme.ActiveChip.Render("Connect")
	}
	b.WriteString("\n" + m.renderRow(fieldSubmit, "", submitBtn))

	if m.errMessage != "" {
		b.WriteString("\n" + m.theme.Error.Render("Error: "+m.errMessage))
	} else if m.statusMessage != "" {
		b.WriteString("\n" + m.theme.Subtitle.Render(m.statusMessage))
	}

	b.WriteString("\n\n" + m.theme.Footer.Render("Tab/Arrows: navigate | Left/Right/Space: cycle option | Enter or Ctrl+S: connect | Ctrl+C: quit"))
	return lipgloss.NewStyle().Padding(1, 2).Render(b.String())
}

func (m ConnectModel) renderRow(f connectField, label, value string) string {
	prefix := "  "
	if m.focus == f {
		prefix = "> "
	}
	if label == "" {
		return prefix + value + "\n"
	}
	return fmt.Sprintf("%s%-16s %s\n", prefix, m.theme.Label.Render(label+":"), value)
}

func indexOf[T comparable](items []T, target T) int {
	for i, item := range items {
		if item == target {
			return i
		}
	}
	return 0
}
