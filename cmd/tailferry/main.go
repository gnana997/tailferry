// Command tailferry ships container logs from a Kubernetes node to Loki.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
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
// Log lines go to out, and messages about them go to errOut, so that
// "tailferry --file 0.log > app.txt" saves only the log lines.
func run(ctx context.Context, args []string, out io.Writer, errOut io.Writer) error {

	fs := flag.NewFlagSet("tailferry", flag.ContinueOnError)

	printVersion := fs.Bool("version", false, "version of the tailferry")
	filePath := fs.String("file", "", "provide a log file path to process")
	followFlag := fs.Bool("follow", false, "keep reading as the file grows, until Ctrl-C")
	positionsPath := fs.String("positions", "", "with --follow: file that remembers how far each log was read, so a restart continues there")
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

	if *filePath == "" {
		return errors.New("no log file given, use --file")
	}

	if *positionsPath != "" && !*followFlag {
		return errors.New("--positions needs --follow")
	}

	var skippedLines map[cri.Reason]int
	if *followFlag {
		saved, err := loadPositions(*positionsPath, errOut)
		if err != nil {
			return err
		}

		p := cri.NewProcessor(out, 256*1024)
		lastSave := time.Now()
		err = tail.FollowFile(ctx, *filePath, 250*time.Millisecond, saved[*filePath], func(line string, pos positions.Position) error {
			if err := p.HandleLine(line); err != nil {
				return err
			}
			saved[*filePath] = pos

			// Save only when no half message is waiting in the joiner. Then
			// everything up to pos has really been written to out.
			if *positionsPath != "" && p.Idle() && time.Since(lastSave) >= saveEvery {
				if err := positions.Save(*positionsPath, saved); err != nil {
					return err
				}
				lastSave = time.Now()
			}
			return nil
		})
		if err != nil {
			return err
		}

		// Close writes the half messages that are still waiting. Only after
		// that has worked is everything up to the last position written.
		if err := p.Close(); err != nil {
			return err
		}
		if *positionsPath != "" {
			if err := positions.Save(*positionsPath, saved); err != nil {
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

	// Go loops over a map in a random order, so sort the reasons first.
	totalSkipped := 0
	skippedGroupLog := ""
	for _, reason := range slices.Sorted(maps.Keys(skippedLines)) {
		totalSkipped += skippedLines[reason]
		skippedGroupLog += fmt.Sprintf("\t%s: %d\n", reason, skippedLines[reason])
	}

	if totalSkipped > 0 {
		if _, err := fmt.Fprintf(errOut, "Skipped Lines: %d\n%s", totalSkipped, skippedGroupLog); err != nil {
			return err
		}
	}

	return nil
}

// loadPositions reads the positions file at path. With no path, or no file
// yet, every log starts from the beginning. A broken file is reported on errOut
// and ignored, because sending some lines twice is better than stopping.
func loadPositions(path string, errOut io.Writer) (map[string]positions.Position, error) {
	if path == "" {
		return map[string]positions.Position{}, nil
	}
	saved, err := positions.Load(path)
	if errors.Is(err, positions.ErrInvalid) {
		if _, err := fmt.Fprintf(errOut, "tailferry: ignoring %s, starting from the beginning: %v\n", path, err); err != nil {
			return nil, err
		}
		return map[string]positions.Position{}, nil
	}
	if err != nil {
		return nil, err
	}
	return saved, nil
}
