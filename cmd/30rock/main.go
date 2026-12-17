// Command 30rock is 30rock's tray application (AGENTS.md, "The front end's code").
//
// One copy runs on the computer. Started while one runs in this session, it opens that copy's
// window and exits; while one runs in another session, it says so and exits.
//
// With --start, it starts unless a copy runs anywhere on the computer, and otherwise exits
// without a word or a window, as srtrelay-sync-frontend's flag does. With --quit, it asks the
// running copy to quit, and exits.
package main

// The icons first, which go-winres then builds into the program with the manifest and the
// version.
//go:generate go run ./icons -ico winres -svg icons/app.svg
//go:generate go tool go-winres make --arch amd64

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/regulad/30rock/internal/diagnostics"
	"github.com/regulad/30rock/internal/settings"
	"github.com/tailscale/walk"
	"golang.org/x/sys/windows"
)

// The named events a copy started later signals the running copy through, in the session's own
// namespace: show opens its window, and quit quits it.
const (
	showEvent = `Local\30rock.show`
	quitEvent = `Local\30rock.quit`
)

// runningMutex is held by the running copy, in the namespace every session shares, so that a copy
// started in another session finds it: one copy labels vMix's replays.
const runningMutex = `Global\30rock`

// The flags that start 30rock without a window and quit it, as srtrelay-sync-frontend's do.
const (
	startFlag = "start"
	quitFlag  = "quit"
)

// errElsewhere is why a copy started while another runs in another session exits.
var errElsewhere = errors.New("30rock is already running for another user of this computer")

func main() {
	start := flag.Bool(startFlag, false, "start unless a copy runs, opening no window, and otherwise exit")
	quit := flag.Bool(quitFlag, false, "ask the running copy to quit, and exit")
	flag.Parse()
	if *quit {
		// Nothing to quit if no copy runs.
		signal(quitEvent)
		return
	}
	err := run(*start)
	if *start && errors.Is(err, errElsewhere) {
		// --start asks only that a copy run, and one does.
		return
	}
	if err != nil {
		slog.Error("exiting", "error", err)
		// Sends the error, which os.Exit wouldn't wait for.
		diagnostics.Stop()
		walk.MsgBox(nil, title, err.Error(), walk.MsgBoxIconError)
		os.Exit(1)
	}
}

// signal sets the named event, if it exists, and reports whether it did.
func signal(name string) bool {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false
	}
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, p)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	return windows.SetEvent(h) == nil
}

// createEvent creates the named event, auto-resetting, and reports whether this copy is the
// first to: a copy started while another runs opens the running copy's event instead.
func createEvent(name string) (windows.Handle, bool, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, false, err
	}
	h, err := windows.CreateEvent(nil, 0, 0, p)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return h, false, nil
	} else if err != nil {
		return 0, false, err
	}
	return h, true, nil
}

// claimRunning creates runningMutex, and returns errElsewhere if a copy in another session holds
// it already: one of another user's, whose mutex this user may not open, or this user's own.
func claimRunning() (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(runningMutex)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateMutex(nil, false, p)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(h)
		return 0, errElsewhere
	} else if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return 0, errElsewhere
	} else if err != nil {
		return 0, err
	}
	return h, nil
}

// run runs 30rock, unless a copy runs already. start says that it was started with --start,
// which opens no copy's window.
func run(start bool) error {
	show, first, err := createEvent(showEvent)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(show)
	if !first {
		// The running copy opens its window instead, unless --start started this one.
		if !start {
			windows.SetEvent(show)
		}
		return nil
	}
	// Before anything of this copy's own, such as its log, which another copy of the same user's
	// may be writing.
	running, err := claimRunning()
	if err != nil {
		return err
	}
	defer windows.CloseHandle(running)
	quit, _, err := createEvent(quitEvent)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(quit)

	dir, err := setUpLog()
	if err != nil {
		return err
	}
	crashed := diagnostics.Start(diagnostics.Options{Version: version(), Dir: dir})
	defer diagnostics.Stop()
	// This run, one of the usage statistics (AGENTS.md, "Diagnostics"), which runApp ends as 30rock
	// has started. It's sent then, not as 30rock quits, so that a run is counted however it ends, a
	// crash or a killed process included.
	run := diagnostics.Begin("run", "app.run")
	run.Set("crashed_before", crashed)
	err = runApp(show, quit, run, start)
	run.End(diagnostics.InternalError)
	return err
}

// setUpLog writes the log to log.txt in 30rock's folder, keeping the last run's as log.old.txt,
// and returns the folder.
func setUpLog() (string, error) {
	dir, err := settings.Dir()
	if err != nil {
		return "", fmt.Errorf("making 30rock's folder: %w", err)
	}
	p := filepath.Join(dir, "log.txt")
	os.Rename(p, filepath.Join(dir, "log.old.txt"))
	f, err := os.Create(p)
	if err != nil {
		return "", fmt.Errorf("opening the log: %w", err)
	}
	// Diagnostics report what 30rock itself logs.
	slog.SetDefault(slog.New(diagnostics.Handler(slog.NewTextHandler(f, nil))))
	return dir, nil
}
