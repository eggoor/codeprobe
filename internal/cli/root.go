package cli

import (
	"flag"
	"fmt"
	"os"

	"github.com/eggoor/codeprobe/internal/app"
)

// Execute parses command-line arguments and starts CodeProbe.
func Execute() error {
	flags := flag.NewFlagSet("codeprobe", flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: codeprobe --role <enhancer|examiner>")
		flags.PrintDefaults()
	}

	roleValue := RegisterRoleFlag(flags)

	if err := flags.Parse(os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}

	if *roleValue == "" {
		return fmt.Errorf("missing required --role flag (enhancer or examiner)")
	}

	role, err := ParseRoleFlag(*roleValue)
	if err != nil {
		return err
	}

	return app.Run(role)
}
