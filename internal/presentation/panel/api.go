//go:build windows

package panel

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"kota/internal/application"
	"kota/internal/domain"
	"kota/internal/i18n"
	"kota/internal/infrastructure/storage"
	"kota/internal/infrastructure/system"
	"kota/internal/infrastructure/win32"
	"kota/internal/presentation/hotkey"
	"kota/internal/presentation/taskbar"
	"kota/internal/presentation/toast"
)

const (
	// Title is the Wails window title (the panel finds its window by it).
	Title         = "Kota"
	eventUsage    = "usage"          // Go → UI: new provider data
	eventShown    = "panel:shown"    // Go → UI: panel became visible
	eventSettings = "panel:settings" // Go → UI: show the settings view
	eventUpdate   = "update"         // Go → UI: a newer release (or null)
)

// Services are the application layer's use cases the UI works with.
type Services struct {
	Settings      *application.SettingsService
	Usage         *application.UsageService
	Notifications *application.NotificationService
	History       *application.HistoryService
	Updates       *application.UpdateService
	Credentials   *application.CredentialService
	Catalog       func() []application.ProviderInfo // every supported provider
}

// API connects the services to the taskbar pills and the panel. Its
// exported methods are what the panel page calls (window.go.panel.API).
type API struct {
	ctx     context.Context
	svc     Services
	logos   map[string][]byte
	toaster *toast.Toaster
	pill    *taskbar.Pills
	panel   *panel
	hotkey  *hotkey.Hotkey
}

// NewAPI builds the panel's API; the pills start with the Wails window.
func NewAPI(svc Services, logos map[string][]byte, toaster *toast.Toaster) *API {
	return &API{svc: svc, logos: logos, toaster: toaster, panel: &panel{}}
}

// Hooks are the Wails OnStartup / OnDomReady callbacks.
func Hooks(a *API) (onStartup, onDomReady func(context.Context)) { return a.startup, a.domReady }

func (a *API) startup(ctx context.Context) {
	a.ctx = ctx
	a.panel.onShown = func() {
		runtime.EventsEmit(ctx, eventShown)
		a.svc.Usage.RefreshIfStale(domain.StaleOnOpen)
	}
	p := a.svc.Settings.Prefs()
	o := taskbar.Options{
		Width: domain.ClampWidth(p.CompactWidth), Anchor: p.PillAnchor, Offset0: p.PillOffset == nil,
		Logos: a.logos, Multi: p.AllMonitors, Compact: domain.NormPillStyle(p.PillStyle) == domain.PillCompact,
		OnClick: a.panel.toggle,
		OnMoved: func(anchor string, off int) { // the user dragged a pill
			a.svc.Settings.SetPosition(anchor, &off)
			a.pill.SetPosition(anchor, off) // keep the other monitors in step
		},
		OnMenu: a.onPillMenu,
	}
	if p.PillOffset != nil {
		o.Offset = *p.PillOffset
	}
	a.pill = taskbar.Start(o)
	a.toaster.OnClick = func() { a.panel.show(a.pill.ScreenRect()) } // click on a notification
	a.hotkey = hotkey.Start(func() { a.panel.toggle(a.pill.ScreenRect()) })
	err := a.hotkey.Set(p.Hotkey)
	if err != nil {
		storage.Log("shortcut %q: %v", p.Hotkey, err)
	}
	taskbar.SetMenuShortcut(activeShortcut(p.Hotkey, err))

	a.svc.Usage.OnUsage(func(items []domain.Usage) {
		a.updatePill()
		runtime.EventsEmit(ctx, eventUsage, items)
	})
	a.svc.Usage.OnTick(a.updatePill)
	a.svc.Settings.OnChange(a.updatePill)
	a.svc.Updates.OnChange(func(r *domain.Release) { runtime.EventsEmit(ctx, eventUpdate, forPanel(r)) })
	go application.Supervise("refresh loop", a.svc.Usage.Run)
	go application.Supervise("update check", a.svc.Updates.Run)
	go application.Supervise("active tool", func() {
		system.WatchActiveTool(func() bool { return a.svc.Settings.Prefs().FollowActive }, a.svc.Settings.SetActive)
	})
}

func (a *API) domReady(ctx context.Context) { go a.panel.attach(Title) }

func (a *API) updatePill() {
	if a.pill != nil {
		rows := application.PillRows(a.svc.Usage.Snapshot(), a.svc.Settings.Prefs(), a.svc.Settings.Active(), time.Now())
		a.pill.SetRows(rows)
	}
}

// onPillMenu handles the pill's right-click menu.
// pill is the pill the menu was opened on, so the panel opens on its monitor.
func (a *API) onPillMenu(cmd int, pill win32.Rect) {
	switch cmd {
	case taskbar.MenuOpen:
		a.panel.show(pill)
	case taskbar.MenuRefresh:
		a.svc.Usage.Fetch()
	case taskbar.MenuSettings:
		a.panel.show(pill)
		runtime.EventsEmit(a.ctx, eventSettings)
	case taskbar.MenuResetPosition:
		a.ResetPillPosition()
	case taskbar.MenuQuit:
		a.Quit()
	}
}

// ---------- bound to the panel page ----------

// GetUsage returns the latest data (fetching once if there is none yet).
func (a *API) GetUsage() []domain.Usage { return a.svc.Usage.Latest() }

// Refresh fetches fresh data now.
func (a *API) Refresh() []domain.Usage { return a.svc.Usage.Fetch() }

// GetHistory returns the last 7 days of the charted limits per provider.
func (a *API) GetHistory() []domain.ProviderHistory {
	return a.svc.History.Charts(a.svc.Usage.Snapshot())
}

// GetUpdate returns a newer release, or nil. A winget install is upgraded
// by winget, so it gets the release link only.
func (a *API) GetUpdate() *domain.Release { return forPanel(a.svc.Updates.Current()) }

func forPanel(r *domain.Release) *domain.Release {
	if r == nil || !system.FromWinget() {
		return r
	}
	c := *r
	c.Installable = false
	return &c
}

// OpenUpdate opens the newer release's page in the browser.
func (a *API) OpenUpdate() {
	if u := a.svc.Updates.Current(); u != nil {
		runtime.BrowserOpenURL(a.ctx, u.URL)
		a.panel.hide()
	}
}

// InstallUpdate downloads the newer release, hands it over and quits so it
// can replace this copy. It returns "" or why it didn't work.
func (a *API) InstallUpdate() string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := a.svc.Updates.Install(ctx); err != nil {
		storage.Log("update: %v", err)
		return err.Error()
	}
	runtime.Quit(a.ctx)
	return ""
}

// SetUpdateCheck turns the daily release check on or off.
func (a *API) SetUpdateCheck(on bool) {
	a.svc.Settings.SetUpdateCheck(on)
	if !on {
		a.svc.Updates.Clear()
	}
}

// GetSettings returns the settings view.
func (a *API) GetSettings() application.Settings {
	v := a.svc.Settings.View()
	v.Lang = i18n.Lang()
	return v
}

// GetTranslations is the dictionary for the language in use (English → it).
func (a *API) GetTranslations() map[string]string { return i18n.Dict() }

// SetLanguage switches the interface language ("" = follow Windows) and
// returns the new dictionary.
func (a *API) SetLanguage(lang string) map[string]string {
	i18n.Set(i18n.Resolve(lang, system.UILanguage()))
	a.svc.Settings.SetLanguage(lang) // also redraws the pill in the new language
	return i18n.Dict()
}

// SaveSettings stores the taskbar providers and display mode (the width is
// saved through SetCompactWidth).
func (a *API) SaveSettings(s application.Settings) { a.svc.Settings.SaveDisplay(s.Taskbar, s.Display) }

// SetCompactWidth resizes the taskbar pill (logical px); save=true persists it.
func (a *API) SetCompactWidth(w int, save bool) {
	w = a.svc.Settings.SetWidth(w, save)
	if a.pill != nil {
		a.pill.SetWidth(w)
	}
}

// SetPillStyle switches the taskbar pill between "full" and "compact" and
// returns the style kept.
func (a *API) SetPillStyle(style string) string {
	style = a.svc.Settings.SetPillStyle(style)
	if a.pill != nil {
		a.pill.SetCompact(style == domain.PillCompact)
	}
	return style
}

// ResetPillPosition puts the pill back right before the Start button.
func (a *API) ResetPillPosition() {
	a.svc.Settings.SetPosition("", nil)
	if a.pill != nil {
		a.pill.ResetPosition()
	}
}

// SetAutostart turns "Start with Windows" on or off; returns the new state.
func (a *API) SetAutostart(on bool) bool {
	state, err := a.svc.Settings.SetAutostart(on)
	if err != nil {
		storage.Log("autostart: %v", err)
	}
	return state
}

// SetNotifications turns usage notifications on or off.
func (a *API) SetNotifications(on bool) { a.svc.Settings.SetNotifications(on) }

// SetNotifyLevels sets the warning and critical thresholds (% used) and
// returns the values kept.
func (a *API) SetNotifyLevels(warn, critical int) []int {
	w, c := a.svc.Settings.SetNotifyLevels(warn, critical)
	return []int{w, c}
}

// SetProviderNotify sets one provider's notification override (thresholds
// 0 = the general ones) and returns what was kept.
func (a *API) SetProviderNotify(id string, o domain.ProviderNotify) domain.ProviderNotify {
	return a.svc.Settings.SetProviderNotify(id, o)
}

// SetBudget sets a provider's monthly budget in USD (0 removes it), returns
// the value kept and refreshes so the budget bar appears.
func (a *API) SetBudget(id string, usd float64) float64 {
	v := a.svc.Settings.SetBudget(id, usd)
	go a.svc.Usage.Fetch()
	return v
}

// TestNotification shows a sample notification (settings button).
func (a *API) TestNotification() { a.svc.Notifications.Test() }

// SetFollowActive turns follow mode on or off.
func (a *API) SetFollowActive(on bool) { a.svc.Settings.SetFollowActive(on) }

// SetAllMonitors shows the pill on every monitor's taskbar, or only the main one.
func (a *API) SetAllMonitors(on bool) {
	a.svc.Settings.SetAllMonitors(on)
	if a.pill != nil {
		a.pill.SetMulti(on)
	}
}

// GetProviders lists every supported provider and whether it is set up here.
func (a *API) GetProviders() []application.ProviderInfo {
	if a.svc.Catalog == nil {
		return nil
	}
	return a.svc.Catalog()
}

// GetCredentials lists the providers that need a key, and whether one is set.
func (a *API) GetCredentials() []application.Credential { return a.svc.Credentials.List() }

// SetCredential stores a provider's key and refreshes, so its card appears.
// It returns "" or an error message.
func (a *API) SetCredential(id, key string) string {
	if err := a.svc.Credentials.Set(id, key); err != nil {
		return err.Error()
	}
	go a.svc.Usage.Fetch()
	return ""
}

// ClearCredential removes a provider's key.
func (a *API) ClearCredential(id string) {
	if a.svc.Credentials.Clear(id) == nil {
		go a.svc.Usage.Fetch()
	}
}

// OpenKeyPage opens the page where a provider's key is created.
func (a *API) OpenKeyPage(id string) {
	for _, c := range a.svc.Credentials.List() {
		if c.ID == id && strings.HasPrefix(c.URL, "https://") {
			runtime.BrowserOpenURL(a.ctx, c.URL)
			a.panel.hide()
		}
	}
}

// SetHotkey changes the panel shortcut ("Win+Shift+K", "off", "" = default)
// and returns "" or why it couldn't be registered (the old one is then off).
func (a *API) SetHotkey(spec string) string {
	err := a.hotkey.Set(spec)
	a.svc.Settings.SetHotkey(spec) // kept even on error; the settings show it
	taskbar.SetMenuShortcut(activeShortcut(spec, err))
	if err != nil {
		return err.Error()
	}
	return ""
}

// activeShortcut is the shortcut that works after Set(spec) returned err.
func activeShortcut(spec string, err error) string {
	switch {
	case err != nil || strings.EqualFold(spec, hotkey.Off):
		return ""
	case spec == "":
		return hotkey.Default
	}
	return spec
}

// DefaultHotkey is the shortcut used when none is chosen.
func (a *API) DefaultHotkey() string { return hotkey.Default }

// HidePanel closes the panel (blur, Esc, collapse button).
func (a *API) HidePanel() { a.panel.hideFromUI() }

func (a *API) Quit() { runtime.Quit(a.ctx) }

// Export is the result of ExportHistory.
type Export struct {
	Path  string `json:"path"`  // the saved file
	Error string `json:"error"` // or why it failed
}

// ExportHistory saves the 7-day history as a CSV file in Downloads and
// shows it in Explorer.
func (a *API) ExportHistory() Export {
	name := "kota-history-" + time.Now().Format("2006-01-02-1504") + ".csv"
	path := filepath.Join(system.DownloadsDir(), name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		storage.Log("export: %v", err)
		return Export{Error: err.Error()}
	}
	_, err = f.WriteString("\uFEFF") // BOM: Excel reads the file as UTF-8
	if err == nil {
		err = a.svc.History.ExportCSV(f, a.svc.Usage.Snapshot(), system.CSVFormat())
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		storage.Log("export: %v", err)
		return Export{Error: err.Error()}
	}
	system.RevealFile(path)
	a.panel.hide()
	return Export{Path: path}
}
