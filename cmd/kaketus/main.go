// Command kaketus turns phones into gamepads for local multiplayer games.
//
//	kaketus            run the server (same as `kaketus serve`)
//	kaketus probe      create one virtual pad and wiggle its inputs
//	kaketus version    print the version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/0mlml/kaketus/internal/config"
	"github.com/0mlml/kaketus/internal/gamepad"
	"github.com/0mlml/kaketus/internal/gamepad/fake"
	"github.com/0mlml/kaketus/internal/gamepad/uinput"
	"github.com/0mlml/kaketus/internal/gamepad/vigem"
	"github.com/0mlml/kaketus/internal/httpapi"
	"github.com/0mlml/kaketus/internal/hub"
	"github.com/0mlml/kaketus/internal/layout"
	"github.com/0mlml/kaketus/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && len(args[0]) > 0 && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(args)
	case "probe":
		err = probe(args)
	case "version":
		fmt.Println("kaketus", version)
	case "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "kaketus:", err)
		if standalone {
			explainAndWait(err)
		}
		os.Exit(1)
	}
}

// standalone is set when kaketus owns its console window, i.e. it was
// started by double-clicking it on Windows rather than from a terminal. The
// window then closes as soon as kaketus exits, so errors must wait for the
// user to read them.
var standalone = ownsConsole()

func explainAndWait(err error) {
	if errors.Is(err, gamepad.ErrUnavailable) && platformDriver() == "vigem" {
		fmt.Fprintln(os.Stderr, "\nkaketus needs the free ViGEmBus driver to create game controllers.")
		fmt.Fprint(os.Stderr, "Press Enter to open its download page, or close this window. ")
		waitEnter()
		_ = openBrowser(vigem.DownloadURL)
		return
	}
	fmt.Fprint(os.Stderr, "\nPress Enter to close this window. ")
	waitEnter()
}

func waitEnter() { _, _ = fmt.Scanln() }

func usage() {
	fmt.Fprint(os.Stderr, `Usage: kaketus [command] [flags]

Commands:
  serve     run the server (default)
  probe     create a virtual gamepad and move its inputs, to test setup
  version   print the version

Run "kaketus <command> -h" for flags. Configuration is read from the
environment and from a .env file; see .env.example.
`)
}

func newLogger(level slog.Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}

// platformDriver is the real backend for this OS.
func platformDriver() string {
	if runtime.GOOS == "windows" {
		return "vigem"
	}
	return "uinput"
}

type checkedDriver interface {
	gamepad.Driver
	Check() error
}

// realDriver returns the named backend ("auto" for the platform's) after
// checking that it works on this host.
func realDriver(name string, log *slog.Logger) (gamepad.Driver, error) {
	if name == "auto" || name == "" {
		name = platformDriver()
	}
	var d checkedDriver
	switch name {
	case "vigem":
		d = &vigem.Driver{Log: log}
	default:
		d = &uinput.Driver{Log: log}
	}
	if err := d.Check(); err != nil {
		return nil, err
	}
	return d, nil
}

func newDriver(cfg *config.Config, log *slog.Logger) (gamepad.Driver, error) {
	if cfg.Driver == "fake" {
		return &fake.Driver{Log: log}, nil
	}
	d, err := realDriver(cfg.Driver, log)
	if err != nil {
		return nil, fmt.Errorf("%w\n(set KAKETUS_DRIVER=fake to run without creating real devices)", err)
	}
	return d, nil
}

// findEnvFile returns path, or the file of that name next to the executable
// if path is relative and missing from the working directory. A double-click
// or a shortcut does not always start kaketus in its own folder.
func findEnvFile(path string) string {
	if fileExists(path) || filepath.IsAbs(path) {
		return path
	}
	exe, err := os.Executable()
	if err != nil {
		return path
	}
	if alt := filepath.Join(filepath.Dir(exe), path); fileExists(alt) {
		return alt
	}
	return path
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func serve(args []string) error {
	fl := flag.NewFlagSet("serve", flag.ExitOnError)
	envFile := fl.String("env", ".env", "path to a .env file (ignored if missing; also looked for next to the executable)")
	_ = fl.Parse(args)

	cfg, err := config.Load(findEnvFile(*envFile))
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)

	drv, err := newDriver(cfg, log)
	if err != nil {
		return err
	}
	layouts, err := layout.Open(filepath.Join(cfg.DataDir, "layouts"), log)
	if err != nil {
		return err
	}
	settings, err := config.OpenSettings(cfg, layout.DefaultID)
	if err != nil {
		return err
	}
	h := hub.New(hub.Options{
		Driver: drv, Layouts: layouts, Settings: settings, Log: log,
		Grace: cfg.ReconnectGrace, ServerVersion: version,
	})
	srv := httpapi.New(httpapi.Options{
		Config: cfg, Hub: h, Layouts: layouts, Settings: settings,
		Static: web.Dist(), Log: log, Version: version, DriverName: drv.Name(),
	})
	hs := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() {
		if cfg.TLS() {
			errc <- hs.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
		} else {
			errc <- hs.ListenAndServe()
		}
	}()

	// Give ListenAndServe a moment to fail on e.g. "address in use" before
	// printing the banner.
	select {
	case err := <-errc:
		return err
	case <-time.After(100 * time.Millisecond):
	}
	banner(srv, settings, cfg, drv)
	if standalone {
		// Started by double-click: show the admin page, which has the join
		// screen, instead of expecting the user to type a URL.
		fmt.Println("  Opening the admin page in your browser. Close this window to stop kaketus.")
		fmt.Println("  If Windows asks about the firewall, allow access on private networks so")
		fmt.Println("  phones can connect.")
		fmt.Println()
		if err := openBrowser(adminURL(cfg)); err != nil {
			log.Warn("could not open browser", "err", err)
		}
	}

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
	}
	h.Close()
	sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = hs.Shutdown(sctx)
	return nil
}

// adminURL is the admin page as reached from this machine.
func adminURL(cfg *config.Config) string {
	scheme := "http"
	if cfg.TLS() {
		scheme = "https"
	}
	port := "8080"
	if _, p, err := splitPort(cfg.Listen); err == nil {
		port = p
	}
	return fmt.Sprintf("%s://localhost:%s/admin", scheme, port)
}

func banner(srv *httpapi.Server, settings *config.SettingsStore, cfg *config.Config, drv gamepad.Driver) {
	join := srv.JoinURLWithPIN()
	if q, err := qrcode.New(join, qrcode.Low); err == nil {
		fmt.Println(q.ToSmallString(false))
	}
	fmt.Printf("  kaketus %s (driver: %s)\n\n", version, drv.Name())
	fmt.Printf("  Players:  open %s\n", srv.JoinURL())
	fmt.Printf("            PIN %s  (or scan the QR code above)\n", settings.Get().PIN)
	fmt.Printf("  Admin:    %s\n\n", adminURL(cfg))
}

func splitPort(addr string) (string, string, error) {
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return addr[:i], addr[i+1:], nil
		}
	}
	return "", "", errors.New("no port")
}

func probe(args []string) error {
	fl := flag.NewFlagSet("probe", flag.ExitOnError)
	profileID := fl.String("profile", gamepad.DefaultProfile, "device profile: xbox360, dualshock4 or generic")
	duration := fl.Duration("duration", 15*time.Second, "how long to run")
	driver := fl.String("driver", "auto", "backend: auto, uinput or vigem")
	_ = fl.Parse(args)

	p, ok := gamepad.Profiles[*profileID]
	if !ok {
		return fmt.Errorf("unknown profile %q", *profileID)
	}

	drv, err := realDriver(*driver, nil)
	if err != nil {
		return err
	}
	dev, err := drv.Create(p, "Kaketus Probe")
	if err != nil {
		return err
	}
	defer dev.Close()
	fmt.Printf("Created %q as %s (%s, %04x:%04x).\n", "Kaketus Probe", dev.Info(), p.Name, p.Vendor, p.Product)
	if runtime.GOOS == "windows" {
		fmt.Println(`Watch it in "Set up USB game controllers" (run joy.cpl) or your game's controller settings. Ctrl-C to stop.`)
	} else {
		fmt.Println("Watch it with evtest, jstest-gtk, or your game's controller settings. Ctrl-C to stop.")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *duration)
	defer cancel()

	go func() {
		for r := range dev.Rumble() {
			fmt.Printf("rumble: strong=%d weak=%d for %v\n", r.Strong, r.Weak, r.Duration)
		}
	}()

	t := time.NewTicker(20 * time.Millisecond)
	defer t.Stop()
	start := time.Now()
	for {
		select {
		case <-ctx.Done():
			_ = dev.Apply(gamepad.State{})
			fmt.Println("done")
			return nil
		case now := <-t.C:
			el := now.Sub(start).Seconds()
			// Press one button at a time, 400 ms each, while both sticks
			// circle and the triggers pulse.
			b := gamepad.AllButtons[int(el/0.4)%len(gamepad.AllButtons)]
			a := el * math.Pi
			s := gamepad.State{
				Buttons: 1 << b,
				LX:      int16(math.Cos(a) * 32000), LY: int16(math.Sin(a) * 32000),
				RX: int16(math.Cos(-a) * 32000), RY: int16(math.Sin(-a) * 32000),
				LT: uint8((math.Sin(a) + 1) * 127), RT: uint8((math.Cos(a) + 1) * 127),
			}
			if err := dev.Apply(s); err != nil {
				return err
			}
		}
	}
}
