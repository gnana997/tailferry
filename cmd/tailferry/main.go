// Command tailferry ships container logs from a Kubernetes node to Loki.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/gnana997/tailferry/internal/cri"
	"github.com/gnana997/tailferry/internal/positions"
	"github.com/gnana997/tailferry/internal/tail"
)

// version is replaced with the real version when a release is built.
var version = "dev"

// saveEvery is how often --follow saves positions while it runs. A crash can
// send again at most this much of the log, as duplicates.
const saveEvery = 5 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "tailferry:", err)
		os.Exit(1)
	}
}

// run is the whole program, without the parts that a test can't control.
// Log lines go to out, and tailferry's own messages go to errOut, so that
// "tailferry --file 0.log > app.txt" saves only the log lines.
func run(ctx context.Context, args []string, out io.Writer, errOut io.Writer) error {

	fs := flag.NewFlagSet("tailferry", flag.ContinueOnError)

	printVersion := fs.Bool("version", false, "version of the tailferry")
	filePath := fs.String("file", "", "provide a log file path to process")
	followFlag := fs.Bool("follow", false, "keep reading as the file grows, until Ctrl-C")
	positionsPath := fs.String("positions", "", "with --follow: file that remembers how far each log was read, so a restart continues there")
	// slog.Level knows how to read "debug", "info", "warn" and "error" itself,
	// so TextVar can use it as a flag directly.
	var logLevel slog.Level
	fs.TextVar(&logLevel, "log-level", slog.LevelInfo, "show tailferry's messages from this level up: debug, info, warn or error")
	logFormat := fs.String("log-format", "text", "format of tailferry's messages: text or json")
	fs.SetOutput(errOut)

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if *printVersion {
		_, err := fmt.Fprintf(out, "%s\n", version)
		if err != nil {
			return err
		}
		return nil
	}

	logger, err := newLogger(errOut, *logFormat, logLevel)
	if err != nil {
		return err
	}

	if *filePath == "" {
		return errors.New("no log file given, use --file")
	}

	if *positionsPath != "" && !*followFlag {
		return errors.New("--positions needs --follow")
	}

	var skippedLines map[cri.Reason]int
	if *followFlag {
		saved, err := loadPositions(*positionsPath, logger)
		if err != nil {
			return err
		}

		p := cri.NewProcessor(out, 256*1024)
		lastSave := time.Now()
		err = tail.FollowFile(ctx, logger, *filePath, 250*time.Millisecond, saved[*filePath], func(line string, pos positions.Position) error {
			if err := p.HandleLine(line); err != nil {
				return err
			}

			if p.Idle() {
				saved[*filePath] = pos
			}

			// Save only when no half message is waiting in the joiner. Then
			// everything up to pos has really been written to out.
			if *positionsPath != "" && p.Idle() && time.Since(lastSave) >= saveEvery {
				if err := positions.Save(*positionsPath, saved); err != nil {
					return err
				}
				logger.Debug("saved positions", "path", *positionsPath, "offset", pos.Offset)
				lastSave = time.Now()
			}
			return nil
		})
		if err != nil {
			return err
		}

		if *positionsPath != "" {
			if err := positions.Save(*positionsPath, saved); err != nil {
				return err
			}
			logger.Debug("saved positions on stop", "path", *positionsPath, "offset", saved[*filePath].Offset)
		} else {
			// Close writes the half messages that are still waiting. Only after
			// that has worked is everything up to the last position written.
			if err := p.Close(); err != nil {
				return err
			}
		}
		skippedLines = p.Skipped()
	} else {
		f, err := os.Open(*filePath)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()

		skippedLines, err = cri.ProcessLog(f, out, 256*1024)
		if err != nil {
			return err
		}
	}

	logSkipped(logger, skippedLines)

	return nil
}

// loadPositions reads the positions file at path. With no path, or no file
// yet, every log starts from the beginning. A broken file is reported and
// ignored, because sending some lines twice is better than stopping.
func loadPositions(path string, logger *slog.Logger) (map[string]positions.Position, error) {
	if path == "" {
		return map[string]positions.Position{}, nil
	}
	saved, err := positions.Load(path)
	if errors.Is(err, positions.ErrInvalid) {
		logger.Warn("ignoring broken positions file, reading every log from the start", "path", path, "err", err)
		return map[string]positions.Position{}, nil
	}
	if err != nil {
		return nil, err
	}
	logger.Debug("loaded positions", "path", path, "files", len(saved))
	return saved, nil
}

// newLogger returns the logger for tailferry's own messages. Text is easier
// for people to read; JSON is easier for Loki and other tools to search.
func newLogger(w io.Writer, format string, level slog.Level) (*slog.Logger, error) {
	opts := &slog.HandlerOptions{Level: level}
	switch format {
	case "text":
		return slog.New(slog.NewTextHandler(w, opts)), nil
	case "json":
		return slog.New(slog.NewJSONHandler(w, opts)), nil
	default:
		return nil, fmt.Errorf("unknown --log-format %q, use text or json", format)
	}
}

// logSkipped reports how many lines were skipped, with one count per reason,
// as a single message. Nothing is logged when no line was skipped.
func logSkipped(logger *slog.Logger, skipped map[cri.Reason]int) {
	total := 0
	var reasons []any
	// Go loops over a map in a random order, so sort the reasons first.
	for _, reason := range slices.Sorted(maps.Keys(skipped)) {
		total += skipped[reason]
		reasons = append(reasons, slog.Int(string(reason), skipped[reason]))
	}
	if total > 0 {
		logger.Warn("skipped invalid lines", "total", total, slog.Group("reasons", reasons...))
	}
}
