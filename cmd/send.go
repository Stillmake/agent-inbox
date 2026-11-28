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
  agent-inbox send parent --type done "tests passed"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			mailbox, err := resolveMailboxArg(args[0])
			if err != nil {
				return err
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
			entry, err := st.Post(mailbox, resolveSender(from), msgType, body, cwd)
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
	sendCmd.Flags().StringVar(&from, "from", "", "override sender ID (defaults to $AGENT_INBOX_FROM or $ACTOR_SESSION_ID)")
	sendCmd.Flags().BoolVar(&asJSON, "json", false, "output created message as JSON")

	rootCmd.AddCommand(sendCmd)
}
