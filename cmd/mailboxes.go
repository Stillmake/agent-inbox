package cmd

import (
	"fmt"

	"agent-inbox/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	var asJSON bool

	mailboxesCmd := &cobra.Command{
		Use:   "mailboxes",
		Short: "List all non-empty mailboxes",
		Args:  cobra.NoArgs,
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
			for _, box := range boxes {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%d\tseq=%d\n", box.Name, box.Count, box.LatestSeq)
			}
			return nil
		},
	}

	mailboxesCmd.Flags().BoolVar(&asJSON, "json", false, "output JSON array")

	rootCmd.AddCommand(mailboxesCmd)
}
