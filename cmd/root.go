package cmd

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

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

//go:embed codex-tmux-example.md
var workflowExample string

//go:embed claude-tmux-example.md
var claudeWorkflowExample string

var flagStorePath string

var rootCmd = &cobra.Command{
	Use:   "agent-inbox",
	Short: "Lightweight asynchronous mailboxes for coordinating terminal agents",
	Long: `agent-inbox provides independent named mailboxes backed by a local file
with atomic locking, 7-day retention, header-only listing, and explicit
peek/pop body reading for multi-agent workflows.`,
	SilenceUsage: true,
	CompletionOptions: cobra.CompletionOptions{
		DisableDefaultCmd: true,
	},
}

func init() {
	cobra.EnableCommandSorting = false
	rootCmd.PersistentFlags().StringVar(
		&flagStorePath,
		"store",
		"",
		"path to inbox store JSON file (defaults to user config dir)",
	)
	rootCmd.AddCommand(
		newCreateCmd(),
		newMailboxesCmd(),
		newSendCmd(),
		newListCmd(),
		newPeekCmd(),
		newPopCmd(),
		newWaitCmd(),
		&cobra.Command{
			Use:   "workflow [code|claude]",
			Short: "Show an example workflow for coordinating Codex or Claude workers",
			Args: func(cmd *cobra.Command, args []string) error {
				if len(args) > 1 {
					return usageErr(cmd, fmt.Sprintf("unexpected argument %q", args[1]))
				}
				if len(args) == 1 && args[0] != "code" && args[0] != "codex" && args[0] != "claude" {
					return usageErr(cmd, fmt.Sprintf("unknown workflow %q (choose code or claude)", args[0]))
				}
				return nil
			},
			RunE: func(cmd *cobra.Command, args []string) error {
				example := workflowExample
				if len(args) == 1 && args[0] == "claude" {
					example = claudeWorkflowExample
				}
				_, err := io.WriteString(cmd.OutOrStdout(), example)
				return err
			},
		},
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

func usageErr(cmd *cobra.Command, msg string) error {
	return fmt.Errorf("%s\nUsage: %s\nTry '%s --help' for more information.", msg, cmd.UseLine(), cmd.CommandPath())
}

func requireMailboxArg(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return usageErr(cmd, "missing <mailbox> (run 'agent-inbox mailboxes' to list mailboxes, or 'agent-inbox create <name>' to create one)")
	}
	if len(args) > 1 {
		return usageErr(cmd, fmt.Sprintf("too many arguments: unexpected %q", args[1]))
	}
	if strings.TrimSpace(args[0]) == "" {
		return usageErr(cmd, "<mailbox> cannot be empty")
	}
	return nil
}

func requireMailboxAndMailIDArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return usageErr(cmd, "missing <mailbox> and <mail-id>")
	}
	if strings.TrimSpace(args[0]) == "" {
		return usageErr(cmd, "<mailbox> cannot be empty")
	}
	if len(args) == 1 {
		return usageErr(cmd, fmt.Sprintf("missing <mail-id> (run 'agent-inbox list %s' to see mail IDs)", args[0]))
	}
	if len(args) > 2 {
		return usageErr(cmd, fmt.Sprintf("too many arguments: unexpected %q", args[2]))
	}
	if strings.TrimSpace(args[1]) == "" {
		return usageErr(cmd, "<mail-id> cannot be empty")
	}
	return nil
}

func requireNoArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return usageErr(cmd, fmt.Sprintf("unexpected argument %q", args[0]))
	}
	return nil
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

func writeMailSummariesTable(w io.Writer, mails []store.MailSummary) {
	if len(mails) == 0 {
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tTITLE\tTIME\tFROM")
	for _, m := range mails {
		from := m.From
		if from == "" {
			from = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", m.ID, m.Title, m.Timestamp, from)
	}
	_ = tw.Flush()
}

func writeMailDetail(w io.Writer, m store.Mail) {
	from := m.From
	if from == "" {
		from = "-"
	}
	fmt.Fprintf(w, "ID:    %s\n", m.ID)
	fmt.Fprintf(w, "Title: %s\n", m.Title)
	fmt.Fprintf(w, "Time:  %s\n", m.Timestamp)
	fmt.Fprintf(w, "From:  %s\n\n", from)
	fmt.Fprintln(w, m.Body)
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
