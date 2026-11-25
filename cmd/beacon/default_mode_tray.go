//go:build tray

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/getlantern/systray"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/platform/autostart"
	"github.com/tanzir71/beacon/internal/platform/launch"
	"github.com/tanzir71/beacon/internal/platform/traymenu"
	"github.com/tanzir71/beacon/internal/ui/dashboard"
)

type trayRun struct {
	cancel        context.CancelFunc
	done          chan struct{}
	code          int
	stopRequested bool
}

type trayServer struct {
	mu            sync.Mutex
	parent        context.Context
	options       defaultModeOptions
	active        *trayRun
	address       string
	lastCode      int
	trayReady     bool
	publicSharing bool
	updateNotice  dashboard.UpdateNotice
	updateItem    *systray.MenuItem
}

func runDefaultMode(ctx context.Context, options defaultModeOptions) int {
	options.ServeArguments = removeOpenFlag(options.ServeArguments)
	server := &trayServer{parent: ctx, options: options}
	if _, err := server.start(); err != nil {
		_, _ = commandPrintf(options.Stderr, "cli.trayStartFailed", err)
		return 1
	}

	go func() {
		<-ctx.Done()
		server.stop()
		systray.Quit()
	}()
	systray.Run(func() {
		configureTray(ctx, server)
	}, func() {
		server.stop()
	})
	return server.exitCode()
}

func removeOpenFlag(arguments []string) []string {
	result := make([]string, 0, len(arguments))
	for _, argument := range arguments {
		if argument != "--open" {
			result = append(result, argument)
		}
	}
	return result
}

func (server *trayServer) start() (string, error) {
	server.mu.Lock()
	if server.active != nil {
		address := server.address
		server.mu.Unlock()
		return address, nil
	}
	ctx, cancel := context.WithCancel(server.parent)
	run := &trayRun{cancel: cancel, done: make(chan struct{})}
	server.active = run
	server.mu.Unlock()

	ready := make(chan string, 1)
	go func() {
		run.code = serveCommandContextWithReady(
			ctx,
			server.options.ServeArguments,
			server.options.Stdout,
			server.options.Stderr,
			"",
			func(address string) { ready <- address },
			server.setPublicSharing,
			server.setUpdateNotice,
		)
		close(run.done)
	}()

	select {
	case address := <-ready:
		server.mu.Lock()
		server.address = address
		server.mu.Unlock()
		go server.watch(run)
		return address, nil
	case <-run.done:
		server.mu.Lock()
		server.lastCode = run.code
		if server.active == run {
			server.active = nil
		}
		server.mu.Unlock()
		return "", i18n.Errorf("cli.serverExitedWithCodeBeforeBecomingReady", run.code)
	case <-server.parent.Done():
		cancel()
		<-run.done
		return "", server.parent.Err()
	}
}

func (server *trayServer) watch(run *trayRun) {
	<-run.done
	server.mu.Lock()
	server.lastCode = run.code
	unexpected := server.active == run && !run.stopRequested
	if server.active == run {
		server.active = nil
	}
	server.mu.Unlock()
	if unexpected {
		server.showState(traymenu.Warning)
		systray.Quit()
	}
}

func (server *trayServer) stop() {
	server.mu.Lock()
	run := server.active
	if run == nil {
		server.mu.Unlock()
		return
	}
	run.stopRequested = true
	run.cancel()
	server.mu.Unlock()
	<-run.done
	server.mu.Lock()
	if server.active == run {
		server.active = nil
	}
	server.mu.Unlock()
}

func (server *trayServer) running() bool {
	server.mu.Lock()
	defer server.mu.Unlock()
	return server.active != nil
}

func (server *trayServer) currentAddress() string {
	server.mu.Lock()
	defer server.mu.Unlock()
	return server.address
}

func (server *trayServer) exitCode() int {
	server.mu.Lock()
	defer server.mu.Unlock()
	return server.lastCode
}

func (server *trayServer) setPublicSharing(active bool) {
	server.mu.Lock()
	server.publicSharing = active
	ready := server.trayReady
	state := server.iconStateLocked()
	server.mu.Unlock()
	if ready {
		server.showState(state)
	}
}

func (server *trayServer) setUpdateNotice(notice dashboard.UpdateNotice) {
	server.mu.Lock()
	server.updateNotice = notice
	item := server.updateItem
	server.mu.Unlock()
	refreshUpdateItem(item, notice, commandLocale(server.options.Stderr))
}

func (server *trayServer) attachUpdateItem(item *systray.MenuItem) {
	server.mu.Lock()
	server.updateItem = item
	notice := server.updateNotice
	server.mu.Unlock()
	refreshUpdateItem(item, notice, commandLocale(server.options.Stderr))
}

func (server *trayServer) currentUpdateURL() string {
	server.mu.Lock()
	defer server.mu.Unlock()
	return server.updateNotice.URL
}

func refreshUpdateItem(item *systray.MenuItem, notice dashboard.UpdateNotice, language string) {
	if item == nil {
		return
	}
	if !notice.Available || notice.URL == "" {
		item.Hide()
		return
	}
	item.SetTitle(traymenu.UpdateLabel(notice.Version, language))
	item.Show()
}

func (server *trayServer) refreshIcon() {
	server.mu.Lock()
	ready := server.trayReady
	state := server.iconStateLocked()
	server.mu.Unlock()
	if ready {
		server.showState(state)
	}
}

func (server *trayServer) markTrayReady() {
	server.mu.Lock()
	server.trayReady = true
	state := server.iconStateLocked()
	server.mu.Unlock()
	server.showState(state)
}

func (server *trayServer) iconStateLocked() traymenu.State {
	return traymenu.CurrentState(server.active != nil, server.publicSharing)
}

func (server *trayServer) showState(state traymenu.State) {
	if runtime.GOOS == "windows" {
		systray.SetIcon(traymenu.Icon(state))
	} else {
		systray.SetIcon(traymenu.PNG(state))
	}
	systray.SetTooltip(traymenu.Tooltip(commandLocale(server.options.Stderr), state))
}

func configureTray(ctx context.Context, server *trayServer) {
	language := commandLocale(server.options.Stderr)
	labels := traymenu.Labels(language)
	text := func(key string) string { return i18n.Text(language, "tray."+key) }
	server.markTrayReady()
	systray.SetTitle(text("title"))
	openDashboard := systray.AddMenuItem(labels[0], text("openHint"))
	viewUpdate := systray.AddMenuItem(traymenu.UpdateLabel("", language), text("releaseHint"))
	viewUpdate.Hide()
	server.attachUpdateItem(viewUpdate)
	openApps := systray.AddMenuItem(labels[1], text("folderHint"))
	copyLink := systray.AddMenuItem(labels[2], text("copyHint"))
	systray.AddSeparator()
	pause := systray.AddMenuItem(labels[3], text("pauseHint"))
	autostartEnabled, _ := autostart.Enabled()
	startAtLogin := systray.AddMenuItemCheckbox(labels[4], text("autostartHint"), autostartEnabled)
	systray.AddSeparator()
	runDoctor := systray.AddMenuItem(labels[5], text("doctorHint"))
	quit := systray.AddMenuItem(labels[6], text("quitHint"))

	go func() {
		for {
			select {
			case <-openDashboard.ClickedCh:
				_ = launch.OpenURL(desktopOperatorAddress(server.currentAddress(), server.options.StatePath))
			case <-viewUpdate.ClickedCh:
				if releaseURL := server.currentUpdateURL(); releaseURL != "" {
					_ = launch.OpenURL(releaseURL)
				}
			case <-openApps.ClickedCh:
				if server.options.AppsRoot == "" {
					_ = launch.OpenURL(desktopOperatorAddress(server.currentAddress(), server.options.StatePath))
				} else {
					_ = launch.OpenPath(server.options.AppsRoot)
				}
			case <-copyLink.ClickedCh:
				_ = copyText(ctx, server.currentAddress())
			case <-pause.ClickedCh:
				if server.running() {
					server.stop()
					server.refreshIcon()
					pause.SetTitle(text("resume"))
					openDashboard.Disable()
					copyLink.Disable()
					continue
				}
				if _, err := server.start(); err == nil {
					server.refreshIcon()
					pause.SetTitle(labels[3])
					openDashboard.Enable()
					copyLink.Enable()
				}
			case <-startAtLogin.ClickedCh:
				if startAtLogin.Checked() {
					if err := autostart.Disable(); err == nil {
						startAtLogin.Uncheck()
					}
				} else if err := autostart.Enable(server.options.Executable); err == nil {
					startAtLogin.Check()
				}
			case <-runDoctor.ClickedCh:
				go openDoctorReport(ctx, server.options)
			case <-quit.ClickedCh:
				server.stop()
				systray.Quit()
				return
			case <-ctx.Done():
				return
			}
		}
	}()
}

func copyText(ctx context.Context, value string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.CommandContext(ctx, "clip.exe")
	case "darwin":
		command = exec.CommandContext(ctx, "pbcopy")
	default:
		path, err := exec.LookPath("wl-copy")
		if err != nil {
			return i18n.Errorf("cli.installWlClipboardToCopyTheLinkFromThe")
		}
		// #nosec G204 -- path was resolved by LookPath for the fixed wl-copy program.
		command = exec.CommandContext(ctx, path)
	}
	command.Stdin = bytes.NewBufferString(value)
	return command.Run()
}

func openDoctorReport(ctx context.Context, options defaultModeOptions) {
	// #nosec G204 -- executable is the running Beacon binary and arguments are fixed local paths.
	command := exec.CommandContext(ctx, options.Executable, "--lang", commandLocale(options.Stderr), "doctor", "--config", options.ConfigPath, "--state", options.StatePath)
	output, err := command.CombinedOutput()
	if err != nil && len(output) == 0 {
		output = []byte(i18n.Format(commandLocale(options.Stderr), "cli.doctorRunFailed", err))
	}
	directory, err := os.UserCacheDir()
	if err != nil {
		return
	}
	directory = filepath.Join(directory, "Beacon")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return
	}
	reportPath := filepath.Join(directory, "doctor.txt")
	if err := os.WriteFile(reportPath, output, 0o600); err != nil {
		return
	}
	_ = launch.OpenPath(reportPath)
}
