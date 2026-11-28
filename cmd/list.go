package cmd

import (
	"strings"

	"agent-inbox/internal/store"
	"github.com/spf13/cobra"
)

func newListCmd() *cobra.Command {
	var asJSON bool

	listCmd := &cobra.Command{
		Use:     "list <mailbox>",
		Aliases: []string{"ls"},
		Short:   "List mail titles in a mailbox (read-only, sorted by time)",
		Long: `List mail headers (ID, time, sender, title) in <mailbox>, sorted
chronologically by time. This command is read-only and never removes mails.
Use 'peek' or 'pop' with a mail ID to read its body.`,
		Example: `  agent-inbox list Newton
  agent-inbox list --json Newton`,
		Args: requireMailboxArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			mailbox := strings.TrimSpace(args[0])
			st, err := openStore()
			if err != nil {
				return err
			}
			mails, err := st.List(mailbox)
			if err != nil {
				return err
			}

			if asJSON {
				if mails == nil {
					mails = []store.MailSummary{}
				}
				return writeJSON(cmd.OutOrStdout(), mails)
			}
			writeMailSummariesTable(cmd.OutOrStdout(), mails)
			return nil
		},
	}

	listCmd.Flags().BoolVar(&asJSON, "json", false, "output JSON array")
	return listCmd
}
