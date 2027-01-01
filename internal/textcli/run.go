// Package textcli implements the stdin/stdout text conversion commands.
package textcli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/spf13/pflag"

	"nimbleterminal.dev/ntemoji"
)

// version is what --version prints. A build can set it with
// -ldflags "-X nimbleterminal.dev/ntemoji/internal/textcli.version=v1.2.3".
// Left alone, it is the module version that go install records.
var version = "dev"

func init() {
	if info, ok := debug.ReadBuildInfo(); ok {
		version = resolveVersion(version, info.Main.Version)
	}
}

// resolveVersion keeps a version set at build time, and otherwise takes the
// module's, which is empty or "(devel)" when Go does not know it.
func resolveVersion(set, module string) string {
	if set != "dev" || module == "" || module == "(devel)" {
		return set
	}
	return module
}

// Run returns a process exit code: 0 for success, 2 for usage, 1 for I/O errors.
func Run(reverse bool, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// Diagnostics can include attacker-controlled filenames and flag values.
	safeErrors := ntemoji.NewTerminalSafeWriter(stderr)
	defer safeErrors.Close()
	stderr = safeErrors
	name := "demoji"
	before, after := "", ""
	if reverse {
		name, before, after = "remoji", ":", ":"
	}
	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	flags.SetOutput(stderr)
	locale := flags.String("locale", "en", "CLDR metadata language; unsupported locales fall back to English")
	flags.StringVar(&before, "open", before, "opening name delimiter")
	flags.StringVar(&after, "close", after, "closing name delimiter")
	terminalSafe := flags.Bool("terminal-safe", false, "escape terminal and bidi controls in output")
	help := flags.BoolP("help", "h", false, "show usage and exit")
	list := flags.Bool("list-locales", false, "list bundled language codes and exit")
	showVersion := flags.BoolP("version", "V", false, "print the version and exit")
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s [options] [file|-]\nReads stdin when no file is given; writes converted text to stdout.\n", name)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, pflag.ErrHelp) {
			return 0
		}
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		flags.Usage()
		return 2
	}
	if *help {
		flags.Usage()
		return 0
	}
	if *showVersion {
		fmt.Fprintln(stdout, name+" "+version)
		return 0
	}
	if flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	if *list {
		if _, err := fmt.Fprintln(stdout, strings.Join(ntemoji.Locales(), "\n")); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	input := stdin
	if flags.NArg() == 1 && flags.Arg(0) != "-" {
		file, err := os.Open(flags.Arg(0))
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", name, err)
			return 1
		}
		defer file.Close()
		input = file
	}
	opts := []ntemoji.TextOption{ntemoji.WithTextLocale(*locale), ntemoji.WithDelimiters(before, after)}
	var safeOutput io.WriteCloser
	if *terminalSafe {
		safeOutput = ntemoji.NewTerminalSafeWriter(stdout)
		stdout = safeOutput
	}
	var err error
	if reverse {
		err = ntemoji.Remoji(stdout, input, opts...)
	} else {
		err = ntemoji.Demoji(stdout, input, opts...)
	}
	if safeOutput != nil {
		err = errors.Join(err, safeOutput.Close())
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return 1
	}
	return 0
}
