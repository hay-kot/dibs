package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"
	"io"
	"path/filepath"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"

	"github.com/hay-kot/dibs/internal/commands"
	"github.com/hay-kot/dibs/internal/config"
	"github.com/hay-kot/dibs/internal/paths"
	"github.com/hay-kot/dibs/internal/profiler"
)

var (
	// Build information. Populated at build-time via -ldflags flag.
	version = "dev"
	commit  = "HEAD"
	date    = "now"
)

func build() string {
	if version == "dev" {
		if info, ok := debug.ReadBuildInfo(); ok {
			version = info.Main.Version
			for _, s := range info.Settings {
				switch s.Key {
				case "vcs.revision":
					commit = s.Value
				case "vcs.time":
					date = s.Value
				}
			}
		}
	}

	short := commit
	if len(commit) > 7 {
		short = commit[:7]
	}

	return fmt.Sprintf("%s (%s) %s", version, short, date)
}
func setupLogger(level string, logFile string, noColor bool) error {
	parsedLevel, err := zerolog.ParseLevel(level)
	if err != nil {
		return fmt.Errorf("failed to parse log level: %w", err)
	}

	var output io.Writer = zerolog.ConsoleWriter{Out: os.Stderr, NoColor: noColor}

	if logFile != "" {
		// Create log directory if it doesn't exist
		logDir := filepath.Dir(logFile)
		if err := os.MkdirAll(logDir, 0755); err != nil {
			return fmt.Errorf("failed to create log directory: %w", err)
		}

		// Open log file
		file, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return fmt.Errorf("failed to open log file: %w", err)
		}

		// Write to both console and file
		output = io.MultiWriter(
			zerolog.ConsoleWriter{Out: os.Stderr, NoColor: noColor},
			file,
		)
	}

	log.Logger = log.Output(output).Level(parsedLevel)

	return nil
}

func main() {
	os.Exit(run())
}

func run() int {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

	flags := &commands.Flags{}
	prof := profiler.New(profiler.Options{})

	app := &cli.Command{
		Name:                  "dibs",
		Usage:                 `A CLI for generating port configurations for concurrent development workflows`,
		Version:               build(),
		EnableShellCompletion: true,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "log-level",
				Usage:       "log level (debug, info, warn, error, fatal, panic)",
				Sources:     cli.EnvVars("LOG_LEVEL"),
				Value:       "info",
				Destination: &flags.LogLevel,
			},
			&cli.BoolFlag{
				Name:        "no-color",
				Usage:       "disable colored output",
				Sources:     cli.EnvVars("NO_COLOR"),
				Destination: &flags.NoColor,
			},
			&cli.StringFlag{
				Name:        "log-file",
				Usage:       "path to log file (optional)",
				Sources:     cli.EnvVars("LOG_FILE"),
				Destination: &flags.LogFile,
			},
			&cli.StringFlag{
				Name:        "config",
				Usage:       "path to config file",
				Sources:     cli.EnvVars("CONFIG_FILE"),
				Destination: &flags.ConfigFile,
			},
			&cli.BoolFlag{
				Name:        "pprof",
				Usage:       "enable pprof HTTP endpoint",
				Sources:     cli.EnvVars("PPROF"),
				Destination: &flags.Pprof,
			},
			&cli.StringFlag{
				Name:        "pprof-addr",
				Usage:       "pprof HTTP endpoint address",
				Sources:     cli.EnvVars("PPROF_ADDR"),
				Value:       "127.0.0.1:12345",
				Destination: &flags.PprofAddr,
			},
			&cli.StringFlag{
				Name:        "cpu-profile",
				Usage:       "write CPU profile to file",
				Sources:     cli.EnvVars("CPU_PROFILE"),
				Destination: &flags.CPUProfile,
			},
			&cli.StringFlag{
				Name:        "heap-profile",
				Usage:       "write heap profile to file when the command exits",
				Sources:     cli.EnvVars("HEAP_PROFILE"),
				Destination: &flags.HeapProfile,
			},
			&cli.BoolFlag{
				Name:        "json",
				Usage:       "output in JSON format",
				Destination: &flags.JSON,
			},
		},
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			cfg, err := func() (config.Config, error) {
				if flags.ConfigFile != "" {
					return config.ReadFrom(flags.ConfigFile)
				}
				return config.Read()
			}()
			if err != nil {
				return ctx, fmt.Errorf("loading config: %w", err)
			}

			if flags.LogLevel == "info" && cfg.LogLevel != "" {
				flags.LogLevel = cfg.LogLevel
			}
			if flags.LogFile == "" && cfg.LogFile != "" {
				flags.LogFile = cfg.LogFile
			}
			logFile := flags.LogFile
			if logFile == "" {
				logFile = filepath.Join(paths.DataDir(), "dibs.log")
			}

			if err := setupLogger(flags.LogLevel, logFile, flags.NoColor); err != nil {
				return ctx, err
			}
			pprofAddr := ""
			if flags.Pprof || c.IsSet("pprof-addr") {
				pprofAddr = flags.PprofAddr
			}
			prof = profiler.New(profiler.Options{
				HTTPAddr:    pprofAddr,
				CPUProfile:  flags.CPUProfile,
				HeapProfile: flags.HeapProfile,
			})
			if err := prof.Start(ctx); err != nil {
				return ctx, fmt.Errorf("start profiler: %w", err)
			}

			return ctx, nil
		},
		After: func(ctx context.Context, c *cli.Command) error {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := prof.Stop(shutdownCtx); err != nil {
				return fmt.Errorf("stop profiler: %w", err)
			}
			return nil
		},
	}
	app = commands.NewDoctorCmd(flags).Register(app)
	app = commands.NewInitCmd(flags).Register(app)
	app = commands.NewConfigCmd(flags).Register(app)
	// +scaffold:command:register

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Run(ctx, os.Args); err != nil {
		colorRed := "\033[38;2;215;95;107m"
		colorGray := "\033[38;2;163;163;163m"
		colorReset := "\033[0m"
		if flags.NoColor {
			colorRed = ""
			colorGray = ""
			colorReset = ""
		}
		fmt.Fprintf(os.Stderr, "\n%s╭ Error%s\n%s│%s %s%s%s\n%s╵%s\n",
			colorRed, colorReset,
			colorRed, colorReset, colorGray, err.Error(), colorReset,
			colorRed, colorReset,
		)
		return 1
	}

	return 0
}
