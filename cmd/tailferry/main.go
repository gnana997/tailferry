// Command tailferry ships container logs from a Kubernetes node to Loki.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/gnana997/tailferry/internal/cri"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "tailferry:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer, errOut io.Writer) error {

	fs := flag.NewFlagSet("tailferry", flag.ContinueOnError)

	printVersion := fs.Bool("version", false, "version of the tailferry")
	filePath := fs.String("file", "", "provide a log file path to process")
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

	f, err := os.Open(*filePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	skippedLines, err := cri.ProcessLog(f, out, 256*1024)
	if err != nil {
		return err
	}

	if skippedLines > 0 {
		if _, err := fmt.Fprintf(errOut, "Skipped Lines: %d\n", skippedLines); err != nil {
			return err
		}
	}

	return nil
}
