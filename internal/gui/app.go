package gui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"gleet/internal/config"
)

const (
	// DefaultWindowWidth is the initial desktop window width.
	DefaultWindowWidth float32 = 1080
	// DefaultWindowHeight is the initial desktop window height.
	DefaultWindowHeight float32 = 680
)

// App coordinates the Fyne desktop window and screens for Gleet.
type App struct {
	fyneApp fyne.App
	win     fyne.Window
	store   *config.Store
}

// NewApp creates a Gleet desktop App using a standard Fyne application instance.
func NewApp(store *config.Store) *App {
	return NewAppWithFyne(app.NewWithID("com.gleet.desktop"), store)
}

// NewAppWithFyne creates a Gleet desktop App on top of an existing fyne.App.
// This constructor allows headless unit tests using fyne.io/fyne/v2/test.
func NewAppWithFyne(a fyne.App, store *config.Store) *App {
	a.Settings().SetTheme(NewTheme())

	win := a.NewWindow("Gleet — Fleet Agent Inspector")
	win.Resize(fyne.NewSize(DefaultWindowWidth, DefaultWindowHeight))

	header := widget.NewLabelWithStyle(
		"GLEET // Elasticsearch Fleet",
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)
	placeholder := container.NewCenter(
		widget.NewLabel("GUI skeleton ready."),
	)
	win.SetContent(container.NewPadded(container.NewBorder(header, nil, nil, nil, placeholder)))

	return &App{
		fyneApp: a,
		win:     win,
		store:   store,
	}
}

// Window returns the underlying main Fyne window.
func (a *App) Window() fyne.Window {
	return a.win
}

// Run opens the main window and starts the Fyne event loop.
func (a *App) Run() {
	a.win.ShowAndRun()
}
