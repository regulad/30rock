package main

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/regulad/30rock/internal/annotate"
	"github.com/regulad/30rock/internal/deadlock"
	"github.com/regulad/30rock/internal/diagnostics"
	"github.com/regulad/30rock/internal/pipe"
	"github.com/regulad/30rock/internal/settings"
	"github.com/regulad/30rock/internal/vmix"
	"github.com/tailscale/walk"
	. "github.com/tailscale/walk/declarative"
	"github.com/tailscale/win"
	"golang.org/x/sys/windows"
)

const title = "30rock"

// How often the window and the tray show the status again, and how often 30rock asks vMix's API
// for its state, whose answer is large.
const (
	refreshInterval = 500 * time.Millisecond
	vmixInterval    = 5 * time.Second
)

// width is the width of the window's controls, which its instructions wrap at.
const width = 400

type app struct {
	mw          *walk.MainWindow
	tray        *walk.NotifyIcon
	icons       map[health]*walk.Icon
	matchEdit   *walk.LineEdit
	stopButton  *walk.PushButton
	statusLabel *walk.TextLabel
	vmixLabel   *walk.TextLabel

	pipe   *pipe.Reader
	client *deadlock.Client

	// Only the UI thread touches these. logged is what the log last said of how vMix is, nil
	// until it has said. annotator follows the match, with its run's usage statistic, and
	// broadcasts keeps each match's broadcast's URL that spectating gave, so that following a
	// match again spectates it no more.
	shown      health
	match      uint64
	logged     *wellness
	annotator  *annotate.Annotator
	usage      *diagnostics.Transaction
	broadcasts map[uint64]string

	// mu guards what the goroutine that asks vMix writes.
	mu   sync.Mutex
	vmix vmixStatus
}

// runApp runs the window and the tray until 30rock quits, and ends run as it has started. start
// says that it was started with --start, which starts it in the tray.
func runApp(show, quit windows.Handle, run *diagnostics.Transaction, start bool) error {
	s, err := settings.Load()
	if err != nil {
		slog.Warn("couldn't read the settings, starting from the defaults", "error", err)
	}
	application, err := walk.InitApp()
	if err != nil {
		return err
	}
	a := &app{match: s.MatchID, client: deadlock.New(title + "/" + version()), broadcasts: map[uint64]string{}}
	if err := a.createIcons(); err != nil {
		return err
	}
	if err := a.createWindow(); err != nil {
		return err
	}
	// Once 30rock quits, Windows destroys the window as the process exits: walk's
	// FormBase.Dispose panics after Application.Exit (AGENTS.md, "Pitfalls").
	if err := a.createTray(); err != nil {
		a.mw.Dispose()
		return err
	}
	defer a.tray.Dispose()
	a.pipe = pipe.Start()
	defer a.pipe.Stop()

	go func() {
		defer diagnostics.Recover("waiting on the named events", nil)
		a.watch(show, quit)
	}()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		defer diagnostics.Recover("asking vMix's API", nil)
		a.askVMix(stop)
	}()
	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()
	go func() {
		defer diagnostics.Recover("showing the status", nil)
		for range ticker.C {
			a.mw.Synchronize(a.refresh)
		}
	}()

	// It follows no match until Start/Restart, as Parker decided: the operator hails it as they
	// need it. --start, which vMix's starting runs, starts it in the tray; otherwise it shows its
	// window, where the match is entered.
	if !start {
		a.showWindow()
	}
	a.refresh()
	slog.Info("started", "match_set", a.match != 0, "window_shown", a.mw.Visible())
	run.Set("outcome", "started")
	run.Set("match_set", a.match != 0)
	run.Set("window_shown", a.mw.Visible())
	run.End(diagnostics.OK)
	application.Run()
	a.stopFollowing(true)
	return nil
}

// follow starts following the match, after stopping following any. Each run of the annotator is
// one of the usage statistics (AGENTS.md, "Diagnostics"), which stopFollowing ends.
func (a *app) follow() {
	// The events still pending are the next annotator's, which takes them up, unless none follows.
	a.stopFollowing(a.match == 0)
	if a.match == 0 {
		return
	}
	a.usage = diagnostics.Begin("follow", "match.follow")
	a.usage.Set("broadcast.known", a.broadcasts[a.match] != "")
	a.annotator = annotate.Start(a.match, a.broadcasts[a.match], a.client, a.pipe)
	slog.Info("following the match", "broadcast_known", a.broadcasts[a.match] != "")
}

// stopFollowing stops the annotator, if one runs, and ends its usage statistic with what it
// counted, as srtrelay-sync-frontend's endUsage ends its sources'. With release, it writes the
// events still pending back to what they read before.
func (a *app) stopFollowing(release bool) {
	if a.annotator == nil {
		return
	}
	u := a.annotator.Stop()
	if release {
		a.annotator.Release()
	}
	if b := a.annotator.Broadcast(); b != "" {
		a.broadcasts[a.annotator.Match()] = b
	}
	a.annotator = nil
	t := a.usage
	a.usage = nil
	t.Set("spectated", u.Spectated)
	t.Set("spectate_failures", u.SpectateFailures)
	t.Set("broadcast.ended", u.Ended)
	t.Set("broadcast.tps", u.TPS)
	t.Set("sync.answers", u.Syncs)
	t.Set("query.opens", u.Opens)
	t.Set("query.rows", u.Rows)
	_, slide := a.pipe.SlideAt(time.Now())
	t.Set("pipe.slide", slide)
	t.Set("events.annotated", u.Annotated)
	t.Set("texts.written", u.Written)
	t.Set("texts.write_failures", u.WriteFailures)
	status := diagnostics.OK
	switch {
	case u.Panicked:
		status = diagnostics.InternalError
	case !u.Spectated:
		status = diagnostics.FailedPrecondition
	}
	t.End(status)
	slog.Info("stopped following the match", "annotated", u.Annotated, "written", u.Written,
		"write_failures", u.WriteFailures, "ended", u.Ended)
}

// watch waits on the named events that a copy started later signals.
func (a *app) watch(show, quit windows.Handle) {
	for {
		r, err := windows.WaitForMultipleObjects([]windows.Handle{show, quit}, false, windows.INFINITE)
		if err != nil {
			slog.Error("waiting on the named events", "error", err)
			return
		}
		switch r {
		case windows.WAIT_OBJECT_0:
			a.mw.Synchronize(a.showWindow)
		case windows.WAIT_OBJECT_0 + 1:
			a.mw.Synchronize(a.quit)
			return
		}
	}
}

// askVMix asks vMix's API for its state every vmixInterval, until stop is closed.
func (a *app) askVMix(stop <-chan struct{}) {
	ticker := time.NewTicker(vmixInterval)
	defer ticker.Stop()
	for {
		state, err := vmix.Ask()
		a.mu.Lock()
		a.vmix = vmixStatus{asked: true, state: state, err: err}
		a.mu.Unlock()
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
	}
}

func (a *app) showWindow() {
	a.mw.Show()
	a.mw.BringToTop()
}

func (a *app) quit() {
	walk.App().Exit(0)
}

func (a *app) createWindow() error {
	matchText := ""
	if a.match != 0 {
		matchText = strconv.FormatUint(a.match, 10)
	}
	err := MainWindow{
		AssignTo: &a.mw,
		Title:    title,
		Icon:     a.icons[idle],
		MinSize:  Size{Width: width + 20, Height: 190},
		Size:     Size{Width: width + 20, Height: 200},
		Visible:  false,
		// A brush of the window's own color, without which walk lets DefWindowProc answer its
		// TextLabels' WM_CTLCOLORSTATIC, which draws their text in the window's text color, whatever
		// SetTextColor set: WindowBase.backgroundEffective climbs the parents for a brush, and the
		// MainWindow has none.
		Background: SystemColorBrush{Color: walk.SysColorBtnFace},
		Layout:     VBox{},
		Children: []Widget{
			// A TextLabel, which walk sizes by its text's height at its width: a Label of several
			// lines is sized too short, and clipped. Its MinSize lets it wrap at the window's width:
			// without one, walk keeps it as wide as its widest line.
			TextLabel{MinSize: Size{Width: width}, Text: "Enter the custom game's match ID. 30rock writes what the " +
				"match did into angle 1 of the events you mark in Replay."},
			Composite{
				Layout: HBox{MarginsZero: true},
				Children: []Widget{
					Label{Text: "Match ID"},
					LineEdit{AssignTo: &a.matchEdit, Text: matchText, CueBanner: "154493121",
						MinSize: Size{Width: 120}, MaxSize: Size{Width: 120}},
					PushButton{Text: "Start/Restart", OnClicked: a.restart},
					PushButton{AssignTo: &a.stopButton, Text: "Stop", Enabled: false, OnClicked: a.stop},
					HSpacer{},
				},
			},
			Composite{
				Layout: Grid{Columns: 2, MarginsZero: true},
				Children: []Widget{
					Label{Text: "Match"}, TextLabel{AssignTo: &a.statusLabel, MinSize: Size{Width: width - 50}},
					Label{Text: "vMix"}, TextLabel{AssignTo: &a.vmixLabel, MinSize: Size{Width: width - 50}},
				},
			},
			VSpacer{},
			Composite{
				Layout: HBox{MarginsZero: true},
				Children: []Widget{
					Label{Text: "Built with OSS <3 by"},
					LinkLabel{
						Text:            `<a href="https://t.regulad.xyz">regulad</a>`,
						OnLinkActivated: func(link *walk.LinkLabelLink) { openURL(link.URL()) },
					},
					HSpacer{},
					// CC BY 4.0's attribution, which README.md gives in full.
					LinkLabel{
						Text: `Icon: <a href="https://fontawesome.com/icons/person-skating">Font Awesome</a>, ` +
							`<a href="https://creativecommons.org/licenses/by/4.0/">CC BY 4.0</a>`,
						OnLinkActivated: func(link *walk.LinkLabelLink) { openURL(link.URL()) },
					},
				},
			},
		},
	}.Create()
	if err != nil {
		return err
	}
	// walk shows a MainWindow's toolbar, though it has no buttons, over the top of the window's
	// controls, and moves between controls with Tab only in its dialogs. This is a workaround
	// for https://github.com/tailscale/walk/issues/134.
	// The window isn't shown yet, so walk's SetVisible, which compares with IsWindowVisible,
	// wouldn't hide the toolbar.
	win.ShowWindow(a.mw.ToolBar().Handle(), win.SW_HIDE)
	walk.App().AddPreTranslateHandlerForHWND(a.mw.Handle(), dialogNavigation{a.mw})
	stackInOrder(a.mw)
	// Closing the window hides it: 30rock keeps running in the tray.
	a.mw.SetExitOnClose(false)
	a.mw.Closing().Attach(func(canceled *bool, _ walk.CloseReason) {
		*canceled = true
		a.mw.Hide()
	})
	a.handleSessionEnd()
	return nil
}

// handleSessionEnd has the window end 30rock's run as Windows ends the session, or as Restart
// Manager closes 30rock, both of which send WM_ENDSESSION to its top-level windows. walk handles
// neither that nor WM_QUERYENDSESSION, which it leaves to DefWindowProc, whose TRUE lets the
// session end. So the window's procedure is subclassed, as walk subclasses the windows of system
// classes (attachHWND in its window.go). walk registers the main window's class itself, so it has
// no procedure of its own to put back.
func (a *app) handleSessionEnd() {
	var prev uintptr
	proc := syscall.NewCallback(func(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
		if msg == win.WM_ENDSESSION && wParam != 0 {
			a.endSession(lParam)
		}
		return win.CallWindowProc(prev, hwnd, msg, wParam, lParam)
	})
	prev = win.SetWindowLongPtr(a.mw.Handle(), win.GWLP_WNDPROC, proc)
}

// endSession sends what diagnostics hold while WM_ENDSESSION is handled: Microsoft's docs for it
// say the session "can end any time after all applications have returned from processing this
// message." Then it quits, as Restart Manager's message (ENDSESSION_CLOSEAPP) says the application
// "must": at the end of the session, Windows ends it anyway.
func (a *app) endSession(lParam uintptr) {
	slog.Info("Windows is ending the session",
		"logoff", lParam&win.ENDSESSION_LOGOFF != 0,
		"closeapp", lParam&win.ENDSESSION_CLOSEAPP != 0,
		"critical", lParam&win.ENDSESSION_CRITICAL != 0)
	a.stopFollowing(true)
	diagnostics.Stop()
	walk.App().Exit(0)
}

// dialogNavigation gives a window a dialog's keyboard navigation: Tab, the arrow keys and
// mnemonics move between its controls.
type dialogNavigation struct{ mw *walk.MainWindow }

func (d dialogNavigation) OnPreTranslate(msg *win.MSG) bool {
	if !win.IsDialogMessage(d.mw.Handle(), msg) {
		return false
	}
	// IsDialogMessage dispatched the message, so walk's message loop skips what it does after
	// dispatching one: the layout that the message's handlers asked for. walk's own dialogs run it
	// the same way (DefaultModalPreTranslate).
	d.mw.OnPostDispatch()
	return true
}

// stackInOrder puts each container's controls in z-order as walk made them, which is the order
// Tab moves through them in: walk stacks them the other way around.
func stackInOrder(c walk.Container) {
	children := c.Children()
	for i := range children.Len() {
		child := children.At(i)
		win.SetWindowPos(child.Handle(), win.HWND_BOTTOM, 0, 0, 0, 0,
			win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE)
		if inner, ok := child.(walk.Container); ok {
			stackInOrder(inner)
		}
	}
}

// restart saves the match the window shows as the one to follow, and follows it from the start
// again.
func (a *app) restart() {
	text := strings.TrimSpace(a.matchEdit.Text())
	var match uint64
	if text != "" {
		var err error
		if match, err = strconv.ParseUint(text, 10, 64); err != nil || match == 0 {
			walk.MsgBox(a.mw, title, fmt.Sprintf("%q isn't a match's ID, which is a number such as 154493121.", text),
				walk.MsgBoxIconWarning)
			return
		}
	}
	if err := settings.Save(settings.Settings{MatchID: match}); err != nil {
		walk.MsgBox(a.mw, title, "Couldn't save the match: "+err.Error(), walk.MsgBoxIconError)
		return
	}
	a.match = match
	a.matchEdit.SetText(text)
	slog.Info("set the match to follow", "match_set", match != 0)
	a.follow()
	a.refresh()
}

// stop stops following the match, which Start/Restart follows again from the start, and releases
// the events still pending, which nothing will annotate.
func (a *app) stop() {
	if a.annotator == nil {
		return
	}
	slog.Info("stopping following the match")
	a.stopFollowing(true)
	a.refresh()
}

// refresh shows the status, in the window and the tray.
func (a *app) refresh() {
	a.mu.Lock()
	v := a.vmix
	a.mu.Unlock()
	var f followStatus
	if a.annotator != nil {
		f.Status = a.annotator.Status()
		f.following = true
	}
	_, f.slide = a.pipe.SlideAt(time.Now())
	vmixText, vmixHealth := vmixLine(v, f)
	setLine(a.vmixLabel, vmixText, vmixHealth)
	matchText, matchHealth := matchLine(a.match, f)
	setLine(a.statusLabel, matchText, matchHealth)
	trayText, h := tray(matchText, matchHealth, vmixText, vmixHealth)
	a.setHealth(h, trayText)
	if a.stopButton.Enabled() != f.following {
		a.stopButton.SetEnabled(f.following)
	}
	now := wellness{vmix: vmixHealth == following, vmixAsked: v.asked, health: h, following: f.following,
		stage: f.Stage, slide: f.slide, replay: f.ReplayErr == nil, writes: f.WriteErr == nil, lagging: f.Lagging}
	if a.logged == nil || *a.logged != now {
		a.logged = &now
		slog.Info("status", "vmix_ok", now.vmix, "vmix_asked", v.asked, "health", int(h), "following", f.following,
			"stage", int(f.Stage), "slide", f.slide, "replay_ok", now.replay, "writes_ok", now.writes, "lagging", f.Lagging)
	}
}

// setLine shows a status line in the color of its health, repainting it only where either changed.
// A TextLabel draws its text in a static control of its own, whose WM_CTLCOLORSTATIC gives it the
// label's color (the window's Background says why that takes), but SetTextColor invalidates only
// the label's window, so the static control is redrawn with it.
func setLine(l *walk.TextLabel, text string, h health) {
	if c := lineColors[h]; l.TextColor() != c {
		l.SetTextColor(c)
		win.RedrawWindow(l.Handle(), nil, 0, win.RDW_INVALIDATE|win.RDW_ERASE|win.RDW_ALLCHILDREN)
	}
	if l.Text() != text {
		l.SetText(text)
	}
}

// wellness is how 30rock is, which the log says as it changes: whether vMix is well, and whether
// its API has been asked yet, and whether it follows a match and how that goes.
type wellness struct {
	vmix, vmixAsked                bool
	health                         health
	following                      bool
	stage                          annotate.Stage
	slide, replay, writes, lagging bool
}

func (a *app) setHealth(h health, line string) {
	a.tray.SetToolTip(title + ": " + line)
	if h == a.shown {
		return
	}
	a.shown = h
	a.mw.SetIcon(a.icons[h])
	a.tray.SetIcon(a.icons[h])
}

func (a *app) createTray() error {
	tray, err := walk.NewNotifyIcon()
	if err != nil {
		return err
	}
	a.tray = tray
	tray.SetIcon(a.icons[idle])
	tray.SetToolTip(title)
	tray.MouseDown().Attach(func(_, _ int, button walk.MouseButton) {
		if button == walk.LeftButton {
			a.showWindow()
		}
	})
	open := walk.NewAction()
	open.SetText("&Open")
	open.Triggered().Attach(a.showWindow)
	exit := walk.NewAction()
	exit.SetText("&Quit")
	exit.Triggered().Attach(a.quit)
	tray.ContextMenu().Actions().Add(open)
	tray.ContextMenu().Actions().Add(exit)
	return tray.SetVisible(true)
}

func openURL(url string) {
	verb, _ := windows.UTF16PtrFromString("open")
	target, _ := windows.UTF16PtrFromString(url)
	if err := windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		slog.Error("opening a link", "url", url, "error", err)
	}
}
