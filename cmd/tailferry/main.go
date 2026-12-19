// Command tailferry ships container logs from a Kubernetes node to Loki.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "tailferry:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {

	fs := flag.NewFlagSet("tailferry", flag.ContinueOnError)

	printVersion := fs.Bool("version", false, "version of the tailferry")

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
	}

	return nil
}
