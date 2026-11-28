package cmd

import (
	"strings"

	"agent-inbox/internal/store"
	"github.com/spf13/cobra"
)

func newListCmd() *cobra.Command {
	var (
		peek   bool
		pop    bool
		since  uint64
		asJSON bool
	)

	listCmd := &cobra.Command{
		Use:     "list <mailbox>",
		Aliases: []string{"ls"},
		Short:   "Read messages from a mailbox (consumes by default)",
		Long: `Read messages from <mailbox>.
By default, returned messages are removed so concurrent agents do not
process them again. Pass --peek to read without removing.`,
		Example: `  agent-inbox list main
  agent-inbox list --peek main
  agent-inbox list --since 5 --json main`,
		Args: requireMailboxArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			mailbox := strings.TrimSpace(args[0])

			consume := true
			if peek && !pop {
				consume = false
			}

			st, err := openStore()
			if err != nil {
				return err
			}
			messages, err := st.List(mailbox, since, consume)
			if err != nil {
				return err
			}

			if asJSON {
				if messages == nil {
					messages = []store.Message{}
				}
				return writeJSON(cmd.OutOrStdout(), messages)
			}
			writeMessagesTable(cmd.OutOrStdout(), messages)
			return nil
		},
	}

	listCmd.Flags().BoolVar(&peek, "peek", false, "read messages without removing them")
	listCmd.Flags().BoolVar(&pop, "pop", false, "remove messages on read (default)")
	listCmd.Flags().Uint64Var(&since, "since", 0, "only return messages with seq > <since>")
	listCmd.Flags().BoolVar(&asJSON, "json", false, "output JSON array")
	return listCmd
}
