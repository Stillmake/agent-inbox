package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"agent-inbox/internal/store"
	"github.com/spf13/cobra"
)

func newWaitCmd() *cobra.Command {
	var (
		timeoutSeconds int
		asJSON         bool
	)

	waitCmd := &cobra.Command{
		Use:   "wait <mailbox>",
		Short: "Block until a new mail arrives, then print the mailbox list (exit 124 on timeout)",
		Long: `Wait for a new mail to arrive in <mailbox> after this command starts.
When a new mail arrives, prints the mailbox's title list without consuming
any mail so you can choose to 'peek' or 'pop'. Exits with code 124 on timeout.`,
		Example: `  agent-inbox wait Newton
  agent-inbox wait Newton --timeout 30
  agent-inbox wait Newton --json`,
		Args: requireMailboxArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			if timeoutSeconds <= 0 {
				return fmt.Errorf("--timeout must be a positive integer")
			}
			mailbox := strings.TrimSpace(args[0])

			st, err := openStore()
			if err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(cmd.Context(), time.Duration(timeoutSeconds)*time.Second)
			defer cancel()

			mails, err := st.Wait(ctx, mailbox)
			if err != nil {
				if errors.Is(err, store.ErrTimeout) {
					cmd.SilenceErrors = true
					return &ExitError{Code: 124}
				}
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

	waitCmd.Flags().IntVarP(&timeoutSeconds, "timeout", "t", 60, "max seconds to wait")
	waitCmd.Flags().BoolVar(&asJSON, "json", false, "output JSON array")
	return waitCmd
}
