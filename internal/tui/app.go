package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"gleet/internal/config"
	"gleet/internal/elastic"
	"gleet/internal/fleet"
)

type screenState int

const (
	screenConnect screenState = iota
	screenAgents
)

type connectedMsg struct {
	profile config.Profile
	client  *elastic.Client
	info    elastic.ClusterInfo
}

type connectErrMsg struct {
	err error
}

type snapshotMsg struct {
	snapshot fleet.Snapshot
}

type snapshotErrMsg struct {
	err error
}

type pollTickMsg struct{}

// AppModel is the root Bubble Tea model coordinating connection, polling,
// search/filtering, and agent inspection.
type AppModel struct {
	theme   Theme
	store   *config.Store
	screen  screenState
	connect ConnectModel
	agents  AgentsModel

	profile      config.Profile
	clusterInfo  elastic.ClusterInfo
	fleetService *fleet.Service

	searchInput   textinput.Model
	searchFocused bool
	outputIdx     int
	policyIdx     int

	refreshing bool
	errBanner  string
	width      int
	height     int

	// Bounding box for the clickable [R] Refresh button.
	refreshMinX int
	refreshMaxX int
	refreshMinY int
	refreshMaxY int
}

// NewAppModel initializes the application on the connection screen.
func NewAppModel(store *config.Store) AppModel {
	theme := DefaultTheme()
	search := textinput.New()
	search.Placeholder = "Search hostname, ID, IP, policy, output..."
	search.CharLimit = 128
	search.Width = 40

	return AppModel{
		theme:       theme,
		store:       store,
		screen:      screenConnect,
		connect:     NewConnectModel(theme, store),
		agents:      NewAgentsModel(theme),
		searchInput: search,
		width:       120,
		height:      30,
	}
}

// Init satisfies tea.Model.
func (m AppModel) Init() tea.Cmd {
	return textinput.Blink
}

// Update routes messages to the active screen and handles async Elastic calls.
func (m AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.agents.SetSize(msg.Width, msg.Height)
		m.updateRefreshBounds()
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}

	case ConnectRequestedMsg:
		return m, m.connectCmd(msg)

	case connectedMsg:
		m.profile = msg.profile
		m.clusterInfo = msg.info
		threshold := time.Duration(msg.profile.ActiveThresholdSeconds) * time.Second
		m.fleetService = fleet.NewService(msg.client, threshold)
		m.screen = screenAgents
		m.refreshing = true
		m.errBanner = ""
		m.updateRefreshBounds()
		return m, tea.Batch(m.fetchSnapshotCmd(), m.schedulePollCmd())

	case connectErrMsg:
		m.connect.SetError(msg.err.Error())
		return m, nil

	case snapshotMsg:
		m.refreshing = false
		m.errBanner = ""
		m.agents.SetSnapshot(msg.snapshot)
		return m, nil

	case snapshotErrMsg:
		m.refreshing = false
		m.errBanner = msg.err.Error()
		return m, nil

	case pollTickMsg:
		if m.screen != screenAgents || m.fleetService == nil {
			return m, nil
		}
		m.refreshing = true
		return m, tea.Batch(m.fetchSnapshotCmd(), m.schedulePollCmd())
	}

	if m.screen == screenConnect {
		var cmd tea.Cmd
		m.connect, cmd = m.connect.Update(msg)
		return m, cmd
	}

	return m.updateAgentsScreen(msg)
}

func (m AppModel) updateAgentsScreen(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			if msg.X >= m.refreshMinX && msg.X <= m.refreshMaxX &&
				msg.Y >= m.refreshMinY && msg.Y <= m.refreshMaxY {
				return m.triggerRefresh()
			}
		}
		return m, nil

	case tea.KeyMsg:
		if m.searchFocused {
			switch msg.String() {
			case "esc", "enter":
				m.searchFocused = false
				m.searchInput.Blur()
				return m, nil
			default:
				var cmd tea.Cmd
				m.searchInput, cmd = m.searchInput.Update(msg)
				f := m.agents.Filter()
				f.Query = m.searchInput.Value()
				m.agents.SetFilter(f)
				return m, cmd
			}
		}

		switch msg.String() {
		case "/":
			m.searchFocused = true
			m.searchInput.Focus()
			return m, textinput.Blink
		case "s":
			m.cycleStatusFilter()
			return m, nil
		case "o":
			m.cycleOutputFilter()
			return m, nil
		case "p":
			m.cyclePolicyFilter()
			return m, nil
		case "c":
			m.clearFilters()
			return m, nil
		case "r":
			return m.triggerRefresh()
		case "b", "esc":
			m.screen = screenConnect
			m.connect.SetConnecting(false)
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.agents, cmd = m.agents.Update(msg)
	return m, cmd
}

func (m AppModel) triggerRefresh() (AppModel, tea.Cmd) {
	if m.refreshing || m.fleetService == nil {
		return m, nil
	}
	m.refreshing = true
	m.errBanner = ""
	return m, m.fetchSnapshotCmd()
}

func (m *AppModel) cycleStatusFilter() {
	f := m.agents.Filter()
	switch f.Status {
	case fleet.StatusAll:
		f.Status = fleet.StatusActive
	case fleet.StatusActive:
		f.Status = fleet.StatusInactive
	default:
		f.Status = fleet.StatusAll
	}
	m.agents.SetFilter(f)
}

func (m *AppModel) cycleOutputFilter() {
	outputs := fleet.DistinctOutputTypes(m.agents.Snapshot().Agents)
	f := m.agents.Filter()
	if len(outputs) == 0 {
		f.OutputType = ""
		m.outputIdx = 0
		m.agents.SetFilter(f)
		return
	}
	m.outputIdx = (m.outputIdx + 1) % (len(outputs) + 1)
	if m.outputIdx == 0 {
		f.OutputType = ""
	} else {
		f.OutputType = outputs[m.outputIdx-1]
	}
	m.agents.SetFilter(f)
}

func (m *AppModel) cyclePolicyFilter() {
	policies := fleet.DistinctPolicyIDs(m.agents.Snapshot().Agents)
	f := m.agents.Filter()
	if len(policies) == 0 {
		f.PolicyID = ""
		m.policyIdx = 0
		m.agents.SetFilter(f)
		return
	}
	m.policyIdx = (m.policyIdx + 1) % (len(policies) + 1)
	if m.policyIdx == 0 {
		f.PolicyID = ""
	} else {
		f.PolicyID = policies[m.policyIdx-1]
	}
	m.agents.SetFilter(f)
}

func (m *AppModel) clearFilters() {
	m.searchInput.SetValue("")
	m.outputIdx = 0
	m.policyIdx = 0
	m.agents.SetFilter(fleet.FilterOptions{Status: fleet.StatusAll})
}

func (m *AppModel) updateRefreshBounds() {
	btnWidth := 15
	m.refreshMaxX = m.width - 2
	m.refreshMinX = m.refreshMaxX - btnWidth
	m.refreshMinY = 0
	m.refreshMaxY = 2
}

func (m AppModel) connectCmd(req ConnectRequestedMsg) tea.Cmd {
	return func() tea.Msg {
		secret := req.Secret
		if req.Save && m.store != nil {
			if err := m.store.Save(req.Profile, secret); err != nil {
				return connectErrMsg{err: err}
			}
			saved, err := m.store.Get(req.Profile.Name)
			if err == nil {
				req.Profile = saved
			}
		}

		if secret == "" && req.Profile.Auth.SecretRef != "" && m.store != nil {
			resolved, err := m.store.ResolveProfileSecret(req.Profile)
			if err != nil {
				return connectErrMsg{err: err}
			}
			secret = resolved
		} else if secret == "" && strings.HasPrefix(req.Profile.Auth.SecretRef, "env:") {
			resolved, err := config.ResolveSecret(req.Profile.Auth.SecretRef, nil)
			if err != nil {
				return connectErrMsg{err: err}
			}
			secret = resolved
		}

		client, err := elastic.NewClient(req.Profile, secret)
		if err != nil {
			return connectErrMsg{err: err}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		info, err := client.Ping(ctx)
		if err != nil {
			return connectErrMsg{err: err}
		}

		return connectedMsg{
			profile: req.Profile,
			client:  client,
			info:    info,
		}
	}
}

func (m AppModel) fetchSnapshotCmd() tea.Cmd {
	svc := m.fleetService
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		snap, err := svc.FetchSnapshot(ctx, time.Now())
		if err != nil {
			return snapshotErrMsg{err: err}
		}
		return snapshotMsg{snapshot: snap}
	}
}

func (m AppModel) schedulePollCmd() tea.Cmd {
	interval := time.Duration(m.profile.PollingIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = time.Duration(config.DefaultPollingIntervalSeconds) * time.Second
	}
	return tea.Tick(interval, func(time.Time) tea.Msg {
		return pollTickMsg{}
	})
}

// View renders the active screen.
func (m AppModel) View() string {
	if m.screen == screenConnect {
		return m.connect.View()
	}

	var b strings.Builder
	b.WriteString(m.renderTopBar())
	b.WriteString("\n")
	b.WriteString(m.renderFilterBar())
	b.WriteString("\n")

	if m.errBanner != "" {
		b.WriteString(m.theme.Error.Render("Refresh error: "+m.errBanner) + "\n")
	}

	b.WriteString(m.agents.View())
	b.WriteString("\n")
	b.WriteString(m.theme.Footer.Render("/: search | s: status | o: output | p: policy | c: clear | r or click: refresh | b: profiles | Ctrl+C: quit"))

	return lipgloss.NewStyle().Padding(0, 1).Render(b.String())
}

func (m AppModel) renderTopBar() string {
	snap := m.agents.Snapshot()
	activeCount := 0
	for _, a := range snap.Agents {
		if a.Active {
			activeCount++
		}
	}

	cluster := m.clusterInfo.ClusterName
	if cluster == "" {
		cluster = m.profile.Host
	}
	title := m.theme.Header.Render(fmt.Sprintf("GLEET | %s (ES %s)", cluster, m.profile.ESVersion))

	lastSync := "never"
	if !snap.FetchedAt.IsZero() {
		lastSync = snap.FetchedAt.Local().Format("15:04:05")
	}
	stats := m.theme.Subtitle.Render(fmt.Sprintf("  Agents: %d active / %d total  |  Showing: %d  |  Sync: %s",
		activeCount, len(snap.Agents), m.agents.FilteredCount(), lastSync))

	btnText := "[R] Refresh"
	if m.refreshing {
		btnText = "[*] Syncing"
	}
	btn := m.theme.RefreshButton.Render(btnText)

	left := title + stats
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(btn) - 4
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + btn
}

func (m AppModel) renderFilterBar() string {
	f := m.agents.Filter()

	statusLabel := fmt.Sprintf("Status: %s", f.Status)
	outputVal := f.OutputType
	if outputVal == "" {
		outputVal = "all"
	}
	outputLabel := fmt.Sprintf("Output: %s", outputVal)

	policyVal := f.PolicyID
	if policyVal == "" {
		policyVal = "all"
	}
	policyLabel := fmt.Sprintf("Policy: %s", policyVal)

	searchBox := m.searchInput.View()
	if m.searchFocused {
		searchBox = m.theme.ActiveChip.Render("Search:") + " " + searchBox
	} else {
		searchBox = m.theme.Label.Render("Search (/):") + " " + searchBox
	}

	chips := []string{
		m.renderChip(statusLabel, f.Status != fleet.StatusAll),
		m.renderChip(outputLabel, f.OutputType != ""),
		m.renderChip(policyLabel, f.PolicyID != ""),
	}

	return searchBox + "   " + strings.Join(chips, " ")
}

func (m AppModel) renderChip(text string, active bool) string {
	if active {
		return m.theme.ActiveChip.Render(text)
	}
	return m.theme.Chip.Render(text)
}
