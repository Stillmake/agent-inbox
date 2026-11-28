package cmd

import (
	"strings"

	"github.com/spf13/cobra"
)

func newPopCmd() *cobra.Command {
	var asJSON bool

	popCmd := &cobra.Command{
		Use:   "pop <mailbox> <mail-id>",
		Short: "Read a mail's full body and remove it from the mailbox",
		Long: `Read the full headers and body of <mail-id> in <mailbox> and atomically
remove it so concurrent agents do not process it again. Both <mailbox>
and <mail-id> are case-insensitive.`,
		Example: `  agent-inbox pop Newton a3f9
  agent-inbox pop Newton a3f9 --json`,
		Args: requireMailboxAndMailIDArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			mailbox := strings.TrimSpace(args[0])
			mailID := strings.TrimSpace(args[1])

			st, err := openStore()
			if err != nil {
				return err
			}
			mail, err := st.Read(mailbox, mailID, true)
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

	popCmd.Flags().BoolVar(&asJSON, "json", false, "output mail as JSON")
	return popCmd
}
