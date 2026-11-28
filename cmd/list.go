package cmd

import (
	"agent-inbox/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	var (
		peek   bool
		pop    bool
		since  uint64
		asJSON bool
	)

	listCmd := &cobra.Command{
		Use:     "list [mailbox]",
		Aliases: []string{"ls"},
		Short:   "Read messages from a mailbox (consumes by default)",
		Long: `Read messages in <mailbox> (defaults to $AGENT_INBOX_ID or $ACTOR_SESSION_ID).
By default, returned messages are removed so concurrent agents do not
process them again. Pass --peek to read without removing.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var rawMailbox string
			if len(args) == 1 {
				rawMailbox = args[0]
			}
			mailbox, err := resolveMailboxArg(rawMailbox)
			if err != nil {
				return err
			}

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
			for _, msg := range messages {
				writeMessageLine(cmd.OutOrStdout(), msg)
			}
			return nil
		},
	}

	listCmd.Flags().BoolVar(&peek, "peek", false, "read messages without removing them")
	listCmd.Flags().BoolVar(&pop, "pop", false, "remove messages on read (default)")
	listCmd.Flags().Uint64Var(&since, "since", 0, "only return messages with seq > <since>")
	listCmd.Flags().BoolVar(&asJSON, "json", false, "output JSON array")

	rootCmd.AddCommand(listCmd)
}
