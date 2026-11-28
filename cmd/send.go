package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

func newSendCmd() *cobra.Command {
	var (
		title  string
		body   string
		asJSON bool
	)

	sendCmd := &cobra.Command{
		Use:   "send <mailbox>",
		Short: "Send a mail with a title and body to a registered mailbox",
		Long: `Send a mail to a registered <mailbox> (by name or full UUID; names are
case-insensitive). Both --title and --body are required. Pass --body -
to read the mail body from stdin. The sender's working directory is
recorded automatically as From.`,
		Example: `  agent-inbox send Newton --title "Build passed" --body "All 42 tests green."
  agent-inbox send Newton -t "Review" -b "Please check PR #12"
  cat report.md | agent-inbox send Newton --title "Report" --body -`,
		Args: requireMailboxArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			mailbox := strings.TrimSpace(args[0])
			if strings.TrimSpace(title) == "" {
				return usageErr(cmd, "missing required flag --title")
			}
			if body == "-" {
				data, err := io.ReadAll(cmd.InOrStdin())
				if err != nil {
					return fmt.Errorf("read body from stdin: %w", err)
				}
				body = string(data)
			}
			if strings.TrimSpace(body) == "" {
				return usageErr(cmd, "missing required flag --body")
			}

			st, err := openStore()
			if err != nil {
				return err
			}
			from, _ := os.Getwd()
			entry, err := st.Post(mailbox, from, title, body)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), entry)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Sent mail %s to %s\n", entry.ID, entry.Mailbox)
			return nil
		},
	}

	sendCmd.Flags().StringVarP(&title, "title", "t", "", "mail title (required)")
	sendCmd.Flags().StringVarP(&body, "body", "b", "", "mail body, or '-' to read from stdin (required)")
	sendCmd.Flags().BoolVar(&asJSON, "json", false, "output created mail as JSON")
	return sendCmd
}
