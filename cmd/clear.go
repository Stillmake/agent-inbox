package cmd

import (
	"github.com/spf13/cobra"
)

func init() {
	clearCmd := &cobra.Command{
		Use:   "clear [mailbox]",
		Short: "Remove all buffered messages from a mailbox",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var rawMailbox string
			if len(args) == 1 {
				rawMailbox = args[0]
			}
			mailbox, err := resolveMailboxArg(rawMailbox)
			if err != nil {
				return err
			}
			st, err := openStore()
			if err != nil {
				return err
			}
			_, err = st.Clear(mailbox)
			return err
		},
	}

	rootCmd.AddCommand(clearCmd)
}
