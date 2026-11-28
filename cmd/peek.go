package cmd

import (
	"strings"

	"github.com/spf13/cobra"
)

func newPeekCmd() *cobra.Command {
	var asJSON bool

	peekCmd := &cobra.Command{
		Use:   "peek <mailbox> <mail-id>",
		Short: "Read a mail's full body without removing it",
		Long: `Read the full headers and body of <mail-id> in <mailbox> without removing
it from the mailbox. Both <mailbox> and <mail-id> are case-insensitive.`,
		Example: `  agent-inbox peek Newton a3f9
  agent-inbox peek Newton a3f9 --json`,
		Args: requireMailboxAndMailIDArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			mailbox := strings.TrimSpace(args[0])
			mailID := strings.TrimSpace(args[1])

			st, err := openStore()
			if err != nil {
				return err
			}
			mail, err := st.Read(mailbox, mailID, false)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), mail)
			}
			writeMailDetail(cmd.OutOrStdout(), mail)
			return nil
		},
	}

	peekCmd.Flags().BoolVar(&asJSON, "json", false, "output mail as JSON")
	return peekCmd
}
