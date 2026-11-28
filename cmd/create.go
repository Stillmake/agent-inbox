package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newCreateCmd() *cobra.Command {
	var asJSON bool

	createCmd := &cobra.Command{
		Use:     "create <name>",
		Aliases: []string{"new"},
		Short:   "Register a new empty mailbox with a name and full UUID",
		Long: `Register a new empty mailbox with a unique case-insensitive <name> and
a generated full UUID v4. Subsequent commands can address the mailbox by
either its name (case-insensitive) or its UUID.`,
		Example: `  agent-inbox create Newton
  agent-inbox create Newton --json`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageErr(cmd, "missing <name>")
			}
			if len(args) > 1 {
				return usageErr(cmd, fmt.Sprintf("too many arguments: unexpected %q", args[1]))
			}
			if strings.TrimSpace(args[0]) == "" {
				return usageErr(cmd, "<name> cannot be empty")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			st, err := openStore()
			if err != nil {
				return err
			}
			box, err := st.Create(name)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), box)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "Created mailbox: %s\n", box.Name)
			fmt.Fprintf(w, "ID: %s\n\n", box.ID)
			fmt.Fprintf(w, "Quick start (address by name %q or ID %q, case-insensitive):\n", box.Name, box.ID)
			fmt.Fprintf(w, "  agent-inbox send %s --title \"Hello\" --body \"build passed\"\n", box.Name)
			fmt.Fprintf(w, "  agent-inbox list %s\n", box.Name)
			fmt.Fprintf(w, "  agent-inbox peek %s <mail-id>   # read without removing\n", box.Name)
			fmt.Fprintf(w, "  agent-inbox pop  %s <mail-id>   # read and remove\n", box.Name)
			fmt.Fprintf(w, "  agent-inbox wait %s --timeout 60\n", box.Name)
			return nil
		},
	}

	createCmd.Flags().BoolVar(&asJSON, "json", false, "output created mailbox as JSON")
	return createCmd
}
