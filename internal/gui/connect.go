package gui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"gleet/internal/config"
)

const newProfileOption = "<New profile>"

var (
	esVersionOptions = []string{string(config.ESVersion8), string(config.ESVersion9)}
	tlsModeOptions   = []string{
		string(config.TLSModeSystem),
		string(config.TLSModeCustomCA),
		string(config.TLSModeMTLS),
		string(config.TLSModeInsecure),
	}
	authTypeOptions = []string{
		string(config.AuthNone),
		string(config.AuthBearer),
		string(config.AuthAPIKey),
		string(config.AuthBasic),
	}
)

// ConnectRequest holds the validated profile and optional plaintext secret
// emitted when the user submits the connection form.
type ConnectRequest struct {
	Profile config.Profile
	Secret  string
	Save    bool
}

// ConnectView renders and manages the Elasticsearch connection profile form.
type ConnectView struct {
	store    *config.Store
	profiles []config.Profile
	onSubmit func(ConnectRequest)
	loading  bool

	profileSelect *widget.Select
	nameEntry     *widget.Entry
	hostEntry     *widget.Entry
	versionSelect *widget.Select
	tlsSelect     *widget.Select
	caEntry       *widget.Entry
	certEntry     *widget.Entry
	keyEntry      *widget.Entry
	authSelect    *widget.Select
	userEntry     *widget.Entry
	secretEntry   *widget.Entry
	saveCheck     *widget.Check
	connectBtn    *widget.Button
	statusLabel   *widget.Label
	progress      *widget.ProgressBarInfinite

	caItem     *widget.FormItem
	certItem   *widget.FormItem
	keyItem    *widget.FormItem
	userItem   *widget.FormItem
	secretItem *widget.FormItem
	form       *widget.Form

	root fyne.CanvasObject
}

// NewConnectView initializes the connection form and loads saved profiles if store is non-nil.
func NewConnectView(store *config.Store, onSubmit func(ConnectRequest)) *ConnectView {
	v := &ConnectView{
		store:    store,
		onSubmit: onSubmit,
	}

	v.nameEntry = widget.NewEntry()
	v.nameEntry.SetPlaceHolder("local-docker")

	v.hostEntry = widget.NewEntry()
	v.hostEntry.SetPlaceHolder("http://localhost:9200")
	v.hostEntry.SetText("http://localhost:9200")

	v.caEntry = widget.NewEntry()
	v.caEntry.SetPlaceHolder("/path/to/ca.crt")

	v.certEntry = widget.NewEntry()
	v.certEntry.SetPlaceHolder("/path/to/client.crt")

	v.keyEntry = widget.NewEntry()
	v.keyEntry.SetPlaceHolder("/path/to/client.key")

	v.userEntry = widget.NewEntry()
	v.userEntry.SetPlaceHolder("elastic")

	v.secretEntry = widget.NewPasswordEntry()
	v.secretEntry.SetPlaceHolder("token, api key, password, or env:VAR")

	v.versionSelect = widget.NewSelect(esVersionOptions, nil)
	v.tlsSelect = widget.NewSelect(tlsModeOptions, func(_ string) {
		v.syncFieldVisibility()
	})
	v.authSelect = widget.NewSelect(authTypeOptions, func(_ string) {
		v.syncFieldVisibility()
	})

	v.profileSelect = widget.NewSelect([]string{newProfileOption}, func(selected string) {
		if v.loading {
			return
		}
		v.onProfileSelected(selected)
	})

	v.saveCheck = widget.NewCheck("Save profile (secret in OS keyring)", nil)
	v.saveCheck.SetChecked(true)

	v.statusLabel = widget.NewLabel("")
	v.statusLabel.Wrapping = fyne.TextWrapWord

	v.progress = widget.NewProgressBarInfinite()
	v.progress.Hide()

	v.connectBtn = widget.NewButton("Connect", v.submit)
	v.connectBtn.Importance = widget.HighImportance

	v.caItem = widget.NewFormItem("CA Cert Path", v.caEntry)
	v.certItem = widget.NewFormItem("Client Cert", v.certEntry)
	v.keyItem = widget.NewFormItem("Client Key", v.keyEntry)
	v.userItem = widget.NewFormItem("Username", v.userEntry)
	v.secretItem = widget.NewFormItem("Secret / Ref", v.secretEntry)

	v.form = widget.NewForm()

	card := widget.NewCard(
		"GLEET // Elasticsearch Fleet",
		"Connect directly to Elasticsearch 8.x or 9.x without Kibana",
		container.NewVBox(
			v.form,
			v.connectBtn,
			v.progress,
			v.statusLabel,
		),
	)
	v.root = container.NewVScroll(container.NewPadded(card))

	v.loading = true
	v.versionSelect.SetSelected(string(config.ESVersion8))
	v.tlsSelect.SetSelected(string(config.TLSModeSystem))
	v.authSelect.SetSelected(string(config.AuthNone))
	v.profileSelect.SetSelected(newProfileOption)
	v.loading = false

	v.ReloadProfiles()
	v.syncFieldVisibility()
	return v
}

// CanvasObject returns the root Fyne object for this view.
func (v *ConnectView) CanvasObject() fyne.CanvasObject {
	return v.root
}

// ReloadProfiles refreshes the saved profile selector from the store.
func (v *ConnectView) ReloadProfiles() {
	if v.store == nil {
		return
	}
	profiles, err := v.store.List()
	if err != nil {
		v.SetError(fmt.Sprintf("Load profiles: %v", err))
		return
	}

	v.loading = true
	defer func() { v.loading = false }()

	v.profiles = profiles
	options := make([]string, 0, len(profiles)+1)
	options = append(options, newProfileOption)
	for _, p := range profiles {
		options = append(options, profileLabel(p))
	}
	v.profileSelect.SetOptions(options)

	if len(profiles) > 0 {
		v.profileSelect.SetSelected(profileLabel(profiles[0]))
		v.loadProfile(profiles[0])
	} else {
		v.profileSelect.SetSelected(newProfileOption)
	}
	v.syncFieldVisibility()
}

// SetError displays a connection or validation error message and re-enables the form.
func (v *ConnectView) SetError(msg string) {
	v.SetConnecting(false)
	v.statusLabel.SetText("Error: " + msg)
}

// SetConnecting toggles the busy state while establishing a connection.
func (v *ConnectView) SetConnecting(busy bool) {
	if busy {
		v.statusLabel.SetText("Connecting to Elasticsearch...")
		v.progress.Show()
		v.connectBtn.Disable()
	} else {
		v.progress.Hide()
		v.connectBtn.Enable()
		if v.statusLabel.Text == "Connecting to Elasticsearch..." {
			v.statusLabel.SetText("")
		}
	}
}

// BuildRequest validates the current form fields and constructs a ConnectRequest.
func (v *ConnectView) BuildRequest() (ConnectRequest, error) {
	secretVal := strings.TrimSpace(v.secretEntry.Text)
	auth := config.AuthConfig{
		Type:     config.AuthType(v.authSelect.Selected),
		Username: strings.TrimSpace(v.userEntry.Text),
	}
	if strings.HasPrefix(secretVal, "env:") {
		auth.SecretRef = secretVal
		secretVal = ""
	}

	profile := config.Profile{
		Name:      strings.TrimSpace(v.nameEntry.Text),
		Host:      strings.TrimSpace(v.hostEntry.Text),
		ESVersion: config.ESVersion(v.versionSelect.Selected),
		TLS: config.TLSConfig{
			Mode:     config.TLSMode(v.tlsSelect.Selected),
			CAPath:   strings.TrimSpace(v.caEntry.Text),
			CertPath: strings.TrimSpace(v.certEntry.Text),
			KeyPath:  strings.TrimSpace(v.keyEntry.Text),
		},
		Auth: auth,
	}
	profile.ApplyDefaults()
	if err := profile.Validate(); err != nil {
		return ConnectRequest{}, err
	}

	return ConnectRequest{
		Profile: profile,
		Secret:  secretVal,
		Save:    v.saveCheck.Checked,
	}, nil
}

func (v *ConnectView) submit() {
	req, err := v.BuildRequest()
	if err != nil {
		v.SetError(err.Error())
		return
	}
	v.SetConnecting(true)
	if v.onSubmit != nil {
		v.onSubmit(req)
	}
}

func (v *ConnectView) onProfileSelected(selected string) {
	if selected == "" || selected == newProfileOption {
		v.resetNewProfile()
		return
	}
	for _, p := range v.profiles {
		if profileLabel(p) == selected {
			v.loadProfile(p)
			v.syncFieldVisibility()
			return
		}
	}
}

func (v *ConnectView) loadProfile(p config.Profile) {
	v.nameEntry.SetText(p.Name)
	v.hostEntry.SetText(p.Host)
	v.caEntry.SetText(p.TLS.CAPath)
	v.certEntry.SetText(p.TLS.CertPath)
	v.keyEntry.SetText(p.TLS.KeyPath)
	v.userEntry.SetText(p.Auth.Username)

	prevLoading := v.loading
	v.loading = true
	v.versionSelect.SetSelected(string(p.ESVersion))
	v.tlsSelect.SetSelected(string(p.TLS.Mode))
	v.authSelect.SetSelected(string(p.Auth.Type))
	v.loading = prevLoading

	if strings.HasPrefix(p.Auth.SecretRef, "env:") {
		v.secretEntry.SetText(p.Auth.SecretRef)
	} else if v.store != nil {
		if sec, err := v.store.ResolveProfileSecret(p); err == nil {
			v.secretEntry.SetText(sec)
		} else {
			v.secretEntry.SetText("")
		}
	} else {
		v.secretEntry.SetText("")
	}
	v.statusLabel.SetText("")
}

func (v *ConnectView) resetNewProfile() {
	v.nameEntry.SetText("")
	v.hostEntry.SetText("http://localhost:9200")
	v.caEntry.SetText("")
	v.certEntry.SetText("")
	v.keyEntry.SetText("")
	v.userEntry.SetText("")
	v.secretEntry.SetText("")

	prevLoading := v.loading
	v.loading = true
	v.versionSelect.SetSelected(string(config.ESVersion8))
	v.tlsSelect.SetSelected(string(config.TLSModeSystem))
	v.authSelect.SetSelected(string(config.AuthNone))
	v.loading = prevLoading

	v.statusLabel.SetText("")
	v.syncFieldVisibility()
}

func (v *ConnectView) syncFieldVisibility() {
	tlsMode := config.TLSMode(v.tlsSelect.Selected)
	authType := config.AuthType(v.authSelect.Selected)

	showCA := tlsMode == config.TLSModeCustomCA || tlsMode == config.TLSModeMTLS
	showMTLS := tlsMode == config.TLSModeMTLS
	showUser := authType == config.AuthBasic
	showSecret := authType != config.AuthNone

	items := []*widget.FormItem{
		widget.NewFormItem("Saved Profile", v.profileSelect),
		widget.NewFormItem("Profile Name", v.nameEntry),
		widget.NewFormItem("Host URL", v.hostEntry),
		widget.NewFormItem("ES Version", v.versionSelect),
		widget.NewFormItem("TLS Mode", v.tlsSelect),
	}
	if showCA {
		v.caEntry.Show()
		items = append(items, v.caItem)
	} else {
		v.caEntry.Hide()
	}
	if showMTLS {
		v.certEntry.Show()
		v.keyEntry.Show()
		items = append(items, v.certItem, v.keyItem)
	} else {
		v.certEntry.Hide()
		v.keyEntry.Hide()
	}
	items = append(items, widget.NewFormItem("Auth Type", v.authSelect))
	if showUser {
		v.userEntry.Show()
		items = append(items, v.userItem)
	} else {
		v.userEntry.Hide()
	}
	if showSecret {
		v.secretEntry.Show()
		items = append(items, v.secretItem)
	} else {
		v.secretEntry.Hide()
	}
	items = append(items, widget.NewFormItem("Persistence", v.saveCheck))

	if v.form != nil {
		v.form.Items = items
		v.form.Refresh()
	}
}

func profileLabel(p config.Profile) string {
	return fmt.Sprintf("%s (%s)", p.Name, p.ESVersion)
}
