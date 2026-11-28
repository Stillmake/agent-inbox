package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"agent-inbox/internal/store"
	"github.com/spf13/cobra"
)

// ExitError carries a specific process exit code (e.g. 124 for wait timeout).
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit status %d", e.Code)
}

var flagStorePath string

var rootCmd = &cobra.Command{
	Use:   "agent-inbox",
	Short: "Lightweight asynchronous mailboxes for coordinating terminal agents",
	Long: `agent-inbox provides independent named mailboxes backed by a local file
with atomic locking, 7-day retention, burn-on-read (pop) semantics, and
blocking wait support for multi-agent workflows.`,
	SilenceUsage: true,
	CompletionOptions: cobra.CompletionOptions{
		DisableDefaultCmd: true,
	},
}

func init() {
	rootCmd.PersistentFlags().StringVar(
		&flagStorePath,
		"store",
		"",
		"path to inbox store JSON file (defaults to user config dir)",
	)
}

// SetVersion sets the CLI version reported by --version.
func SetVersion(v string) {
	rootCmd.Version = v
}

// Execute runs the root Cobra command.
func Execute() error {
	return rootCmd.Execute()
}

func openStore() (*store.Store, error) {
	path := strings.TrimSpace(flagStorePath)
	if path == "" {
		var err error
		path, err = store.DefaultPath()
		if err != nil {
			return nil, err
		}
	}
	return store.Open(path), nil
}

func writeMessageLine(w io.Writer, msg store.Message) {
	sender := msg.From
	if sender == "" {
		sender = "-"
	}
	cwd := msg.Cwd
	if cwd == "" {
		cwd = "-"
	}
	fmt.Fprintf(w, "#%d\t%s\t%s\t[%s]\t%s\t%s\n", msg.Seq, msg.Timestamp, sender, msg.Type, cwd, msg.Message)
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
