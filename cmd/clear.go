package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	clearCmd := &cobra.Command{
		Use:   "clear <mailbox>",
		Short: "Remove all buffered messages from a mailbox",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mailbox := strings.TrimSpace(args[0])
			if mailbox == "" {
				return fmt.Errorf("mailbox cannot be empty")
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
