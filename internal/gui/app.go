package gui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"gleet/internal/config"
	"gleet/internal/elastic"
	"gleet/internal/fleet"
)

const (
	// DefaultWindowWidth is the initial desktop window width.
	DefaultWindowWidth float32 = 1120
	// DefaultWindowHeight is the initial desktop window height.
	DefaultWindowHeight float32 = 680

	filterAllOption = "all"
)

// App coordinates the Fyne desktop window, Elasticsearch connection lifecycle,
// polling, search/filtering, and Fleet agent inspection.
type App struct {
	fyneApp fyne.App
	win     fyne.Window
	store   *config.Store

	connectView *ConnectView
	agentsView  *AgentsView
	agentsRoot  fyne.CanvasObject

	titleLabel   *widget.Label
	statsLabel   *widget.Label
	errLabel     *widget.Label
	refreshBtn   *widget.Button
	backBtn      *widget.Button
	searchEntry  *widget.Entry
	statusSelect *widget.Select
	outputSelect *widget.Select
	policySelect *widget.Select
	clearBtn     *widget.Button

	mu           sync.Mutex
	refreshWg    sync.WaitGroup
	profile      config.Profile
	clusterInfo  elastic.ClusterInfo
	fleetService *fleet.Service
	refreshing   bool
	filterSync   bool
	stopPoll     chan struct{}
}

// NewApp creates a Gleet desktop App using a standard Fyne application instance.
func NewApp(store *config.Store) *App {
	return NewAppWithFyne(app.NewWithID("com.gleet.desktop"), store)
}

// NewAppWithFyne creates a Gleet desktop App on top of an existing fyne.App.
// This constructor allows headless unit tests using fyne.io/fyne/v2/test.
func NewAppWithFyne(fa fyne.App, store *config.Store) *App {
	fa.Settings().SetTheme(NewTheme())

	win := fa.NewWindow("Gleet — Fleet Agent Inspector")
	win.Resize(fyne.NewSize(DefaultWindowWidth, DefaultWindowHeight))

	a := &App{
		fyneApp: fa,
		win:     win,
		store:   store,
	}

	a.connectView = NewConnectView(store, a.handleConnectRequest)
	a.agentsView = NewAgentsView()
	a.agentsRoot = a.buildAgentsScreen()

	win.SetOnClosed(a.stopPolling)
	win.SetContent(a.connectView.CanvasObject())
	return a
}

// Window returns the underlying main Fyne window.
func (a *App) Window() fyne.Window {
	return a.win
}

// Run opens the main window and starts the Fyne event loop.
func (a *App) Run() {
	a.win.ShowAndRun()
}

func (a *App) buildAgentsScreen() fyne.CanvasObject {
	a.titleLabel = widget.NewLabelWithStyle("GLEET", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	a.statsLabel = widget.NewLabel("Agents: 0 active / 0 total  |  Showing: 0  |  Sync: never")

	a.refreshBtn = widget.NewButtonWithIcon("Refresh", theme.ViewRefreshIcon(), a.triggerRefresh)
	a.refreshBtn.Importance = widget.WarningImportance

	a.backBtn = widget.NewButtonWithIcon("Profiles", theme.NavigateBackIcon(), a.showConnectScreen)

	topBar := container.NewHBox(
		a.titleLabel,
		layout.NewSpacer(),
		a.statsLabel,
		a.refreshBtn,
		a.backBtn,
	)

	a.searchEntry = widget.NewEntry()
	a.searchEntry.SetPlaceHolder("Search hostname, ID, IP, policy, output...")
	a.searchEntry.OnChanged = func(q string) {
		a.applyCurrentFilter()
	}

	a.statusSelect = widget.NewSelect(
		[]string{string(fleet.StatusAll), string(fleet.StatusActive), string(fleet.StatusInactive)},
		func(_ string) { a.applyCurrentFilter() },
	)
	a.outputSelect = widget.NewSelect([]string{filterAllOption}, func(_ string) { a.applyCurrentFilter() })
	a.policySelect = widget.NewSelect([]string{filterAllOption}, func(_ string) { a.applyCurrentFilter() })

	a.filterSync = true
	a.statusSelect.SetSelected(string(fleet.StatusAll))
	a.outputSelect.SetSelected(filterAllOption)
	a.policySelect.SetSelected(filterAllOption)
	a.filterSync = false

	a.clearBtn = widget.NewButtonWithIcon("Clear", theme.CancelIcon(), a.clearFilters)

	filterControls := container.NewHBox(
		widget.NewLabel("Status:"),
		a.statusSelect,
		widget.NewLabel("Output:"),
		a.outputSelect,
		widget.NewLabel("Policy:"),
		a.policySelect,
		a.clearBtn,
	)
	filterBar := container.NewBorder(nil, nil, nil, filterControls, a.searchEntry)

	a.errLabel = widget.NewLabel("")
	a.errLabel.Importance = widget.DangerImportance
	a.errLabel.Wrapping = fyne.TextWrapWord
	a.errLabel.Hide()

	header := container.NewVBox(
		topBar,
		widget.NewSeparator(),
		filterBar,
		a.errLabel,
	)

	return container.NewPadded(container.NewBorder(header, nil, nil, nil, a.agentsView.CanvasObject()))
}

func (a *App) showConnectScreen() {
	a.stopPolling()
	a.connectView.SetConnecting(false)
	a.connectView.ReloadProfiles()
	a.win.SetContent(a.connectView.CanvasObject())
}

func (a *App) handleConnectRequest(req ConnectRequest) {
	go func() {
		profile, client, info, err := a.connect(req)
		fyne.Do(func() {
			if err != nil {
				a.connectView.SetError(err.Error())
				return
			}
			a.enterAgentsScreen(profile, client, info)
		})
	}()
}

func (a *App) connect(req ConnectRequest) (config.Profile, *elastic.Client, elastic.ClusterInfo, error) {
	secret := req.Secret
	if req.Save && a.store != nil {
		if err := a.store.Save(req.Profile, secret); err != nil {
			return config.Profile{}, nil, elastic.ClusterInfo{}, err
		}
		if saved, err := a.store.Get(req.Profile.Name); err == nil {
			req.Profile = saved
		}
	}

	if secret == "" && req.Profile.Auth.SecretRef != "" && a.store != nil {
		resolved, err := a.store.ResolveProfileSecret(req.Profile)
		if err != nil {
			return config.Profile{}, nil, elastic.ClusterInfo{}, err
		}
		secret = resolved
	} else if secret == "" && strings.HasPrefix(req.Profile.Auth.SecretRef, "env:") {
		resolved, err := config.ResolveSecret(req.Profile.Auth.SecretRef, nil)
		if err != nil {
			return config.Profile{}, nil, elastic.ClusterInfo{}, err
		}
		secret = resolved
	}

	client, err := elastic.NewClient(req.Profile, secret)
	if err != nil {
		return config.Profile{}, nil, elastic.ClusterInfo{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	info, err := client.Ping(ctx)
	if err != nil {
		return config.Profile{}, nil, elastic.ClusterInfo{}, err
	}

	return req.Profile, client, info, nil
}

func (a *App) enterAgentsScreen(profile config.Profile, client *elastic.Client, info elastic.ClusterInfo) {
	threshold := time.Duration(profile.ActiveThresholdSeconds) * time.Second
	svc := fleet.NewService(client, threshold)

	a.mu.Lock()
	a.profile = profile
	a.clusterInfo = info
	a.fleetService = svc
	a.mu.Unlock()

	a.setError("")
	a.updateHeader()
	a.win.SetContent(a.agentsRoot)

	a.triggerRefresh()
	a.startPolling(time.Duration(profile.PollingIntervalSeconds) * time.Second)
}

func (a *App) triggerRefresh() {
	a.mu.Lock()
	if a.refreshing || a.fleetService == nil {
		a.mu.Unlock()
		return
	}
	a.refreshing = true
	svc := a.fleetService
	a.mu.Unlock()

	a.setError("")
	a.refreshBtn.SetText("Syncing...")
	a.refreshBtn.Disable()

	a.refreshWg.Add(1)
	go func() {
		defer a.refreshWg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		snap, err := svc.FetchSnapshot(ctx, time.Now())

		fyne.Do(func() {
			if err != nil {
				a.setError("Refresh error: " + err.Error())
			} else {
				a.applySnapshot(snap)
			}

			a.refreshBtn.SetText("Refresh")
			a.refreshBtn.Enable()

			a.mu.Lock()
			a.refreshing = false
			a.mu.Unlock()
		})
	}()
}

func (a *App) applySnapshot(snap fleet.Snapshot) {
	a.agentsView.SetSnapshot(snap)
	a.syncFilterOptions(snap.Agents)
	a.updateHeader()
}

func (a *App) syncFilterOptions(agents []fleet.AgentView) {
	a.filterSync = true
	defer func() { a.filterSync = false }()

	outputs := append([]string{filterAllOption}, fleet.DistinctOutputTypes(agents)...)
	curOut := a.outputSelect.Selected
	a.outputSelect.SetOptions(outputs)
	if containsString(outputs, curOut) {
		a.outputSelect.SetSelected(curOut)
	} else {
		a.outputSelect.SetSelected(filterAllOption)
	}

	policies := append([]string{filterAllOption}, fleet.DistinctPolicyIDs(agents)...)
	curPol := a.policySelect.Selected
	a.policySelect.SetOptions(policies)
	if containsString(policies, curPol) {
		a.policySelect.SetSelected(curPol)
	} else {
		a.policySelect.SetSelected(filterAllOption)
	}
}

func (a *App) applyCurrentFilter() {
	if a.filterSync {
		return
	}

	output := a.outputSelect.Selected
	if output == filterAllOption {
		output = ""
	}
	policy := a.policySelect.Selected
	if policy == filterAllOption {
		policy = ""
	}
	status := fleet.StatusFilter(a.statusSelect.Selected)
	if status == "" {
		status = fleet.StatusAll
	}

	a.agentsView.SetFilter(fleet.FilterOptions{
		Query:      a.searchEntry.Text,
		Status:     status,
		OutputType: output,
		PolicyID:   policy,
	})
	a.updateHeader()
}

func (a *App) clearFilters() {
	a.filterSync = true
	a.searchEntry.SetText("")
	a.statusSelect.SetSelected(string(fleet.StatusAll))
	a.outputSelect.SetSelected(filterAllOption)
	a.policySelect.SetSelected(filterAllOption)
	a.filterSync = false

	a.agentsView.SetFilter(fleet.FilterOptions{Status: fleet.StatusAll})
	a.updateHeader()
}

func (a *App) updateHeader() {
	a.mu.Lock()
	cluster := a.clusterInfo.ClusterName
	if cluster == "" {
		cluster = a.profile.Host
	}
	version := a.profile.ESVersion
	a.mu.Unlock()

	if cluster == "" {
		a.titleLabel.SetText("GLEET")
	} else {
		a.titleLabel.SetText(fmt.Sprintf("GLEET | %s (ES %s)", cluster, version))
	}

	snap := a.agentsView.Snapshot()
	activeCount := 0
	for _, ag := range snap.Agents {
		if ag.Active {
			activeCount++
		}
	}
	lastSync := "never"
	if !snap.FetchedAt.IsZero() {
		lastSync = snap.FetchedAt.Local().Format("15:04:05")
	}
	a.statsLabel.SetText(fmt.Sprintf(
		"Agents: %d active / %d total  |  Showing: %d  |  Sync: %s",
		activeCount, len(snap.Agents), a.agentsView.FilteredCount(), lastSync,
	))
}

func (a *App) setError(msg string) {
	if msg == "" {
		a.errLabel.SetText("")
		a.errLabel.Hide()
		return
	}
	a.errLabel.SetText(msg)
	a.errLabel.Show()
}

func (a *App) startPolling(interval time.Duration) {
	a.stopPolling()
	if interval <= 0 {
		interval = time.Duration(config.DefaultPollingIntervalSeconds) * time.Second
	}

	stop := make(chan struct{})
	a.mu.Lock()
	a.stopPoll = stop
	a.mu.Unlock()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				fyne.Do(a.triggerRefresh)
			case <-stop:
				return
			}
		}
	}()
}

func (a *App) stopPolling() {
	a.mu.Lock()
	stop := a.stopPoll
	a.stopPoll = nil
	a.mu.Unlock()

	if stop != nil {
		close(stop)
	}
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
