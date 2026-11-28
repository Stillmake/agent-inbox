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
		from           string
		since          uint64
		timeoutSeconds int
		peek           bool
		pop            bool
		asJSON         bool
	)

	waitCmd := &cobra.Command{
		Use:   "wait <mailbox>",
		Short: "Block until a matching message arrives (exit 124 on timeout)",
		Long: `Wait for a message in <mailbox> and remove it on delivery.
Exits with code 124 if the timeout expires with no matching message.`,
		Example: `  agent-inbox wait main
  agent-inbox wait main --from worker1 --timeout 30
  agent-inbox wait main --peek --json`,
		Args: requireMailboxArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			if timeoutSeconds <= 0 {
				return fmt.Errorf("--timeout must be a positive integer")
			}
			mailbox := strings.TrimSpace(args[0])

			consume := true
			if peek && !pop {
				consume = false
			}

			st, err := openStore()
			if err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(cmd.Context(), time.Duration(timeoutSeconds)*time.Second)
			defer cancel()

			msg, err := st.Wait(ctx, mailbox, from, since, consume)
			if err != nil {
				if errors.Is(err, store.ErrTimeout) {
					cmd.SilenceErrors = true
					return &ExitError{Code: 124}
				}
				return err
			}

			if asJSON {
				return writeJSON(cmd.OutOrStdout(), msg)
			}
			writeMessagesTable(cmd.OutOrStdout(), []store.Message{msg})
			return nil
		},
	}

	waitCmd.Flags().StringVar(&from, "from", "", "only match messages from <id>")
	waitCmd.Flags().Uint64Var(&since, "since", 0, "only match messages with seq > <since>")
	waitCmd.Flags().IntVarP(&timeoutSeconds, "timeout", "t", 60, "max seconds to wait")
	waitCmd.Flags().BoolVar(&peek, "peek", false, "do not remove the matched message")
	waitCmd.Flags().BoolVar(&pop, "pop", false, "remove the matched message on delivery (default)")
	waitCmd.Flags().BoolVar(&asJSON, "json", false, "output JSON object")
	return waitCmd
}
