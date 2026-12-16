package cli

import (
	"flag"
	"fmt"
	"os"

	"github.com/eggoor/codeprobe/internal/version"
)

func executeVersion(args []string) error {
	flags := flag.NewFlagSet("codeprobe version", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	asJSON := flags.Bool("json", false, "print build identity as JSON")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if *asJSON {
		return writeJSON(map[string]string{
			"version": version.Version,
			"commit":  version.Commit,
			"date":    version.Date,
		})
	}
	fmt.Println(version.String())
	return nil
}
