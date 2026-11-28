package cmd

import (
	"fmt"
	"text/tabwriter"

	"agent-inbox/internal/store"
	"github.com/spf13/cobra"
)

func newMailboxesCmd() *cobra.Command {
	var asJSON bool

	mailboxesCmd := &cobra.Command{
		Use:     "mailboxes",
		Short:   "List all registered mailboxes",
		Example: "  agent-inbox mailboxes\n  agent-inbox mailboxes --json",
		Args:    requireNoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := openStore()
			if err != nil {
				return err
			}
			boxes, err := st.ListMailboxes()
			if err != nil {
				return err
			}
			if asJSON {
				if boxes == nil {
					boxes = []store.MailboxSummary{}
				}
				return writeJSON(cmd.OutOrStdout(), boxes)
			}
			if len(boxes) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No mailboxes registered (run 'agent-inbox create <name>' to create one).")
				return nil
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tID\tMESSAGES\tLATEST SEQ")
			for _, box := range boxes {
				seq := "-"
				if box.LatestSeq > 0 {
					seq = fmt.Sprintf("%d", box.LatestSeq)
				}
				fmt.Fprintf(tw, "%s\t%s\t%d\t%s\n", box.Name, box.ID, box.Count, seq)
			}
			_ = tw.Flush()
			return nil
		},
	}

	mailboxesCmd.Flags().BoolVar(&asJSON, "json", false, "output JSON array")
	return mailboxesCmd
}
