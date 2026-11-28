package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	var (
		msgType string
		from    string
		asJSON  bool
	)

	sendCmd := &cobra.Command{
		Use:   "send <mailbox> <message>...",
		Short: "Post a message to a named mailbox",
		Args:  cobra.MinimumNArgs(2),
		Example: `  agent-inbox send main "build passed"
  agent-inbox send main --from worker1 --type done "tests passed"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			mailbox := strings.TrimSpace(args[0])
			if mailbox == "" {
				return fmt.Errorf("mailbox cannot be empty")
			}
			body := strings.TrimSpace(strings.Join(args[1:], " "))
			if body == "" {
				return fmt.Errorf("message cannot be empty")
			}

			st, err := openStore()
			if err != nil {
				return err
			}
			cwd, _ := os.Getwd()
			entry, err := st.Post(mailbox, strings.TrimSpace(from), msgType, body, cwd)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), entry)
			}
			return nil
		},
	}

	sendCmd.Flags().StringVarP(&msgType, "type", "t", "message", "event type label")
	sendCmd.Flags().StringVar(&from, "from", "", "optional sender identifier")
	sendCmd.Flags().BoolVar(&asJSON, "json", false, "output created message as JSON")

	rootCmd.AddCommand(sendCmd)
}
