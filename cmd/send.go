package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

func newSendCmd() *cobra.Command {
	var (
		msgType string
		from    string
		asJSON  bool
	)

	sendCmd := &cobra.Command{
		Use:   "send <mailbox> <message>...",
		Short: "Post a message to a named mailbox",
		Long: `Post a message to a registered <mailbox> (by name or full UUID; names are case-insensitive).
Multiple trailing arguments are joined with spaces.`,
		Example: `  agent-inbox send Newton "build passed"
  agent-inbox send Newton --from worker1 --type done "tests passed"`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageErr(cmd, "missing <mailbox> and <message>")
			}
			if strings.TrimSpace(args[0]) == "" {
				return usageErr(cmd, "<mailbox> cannot be empty")
			}
			if len(args) < 2 || strings.TrimSpace(strings.Join(args[1:], " ")) == "" {
				return usageErr(cmd, "missing <message>")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			mailbox := strings.TrimSpace(args[0])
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
	return sendCmd
}
