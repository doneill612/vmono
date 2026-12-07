package cli

import (
	"cmp"
	"fmt"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

// newConversationsCmd builds `vmono conversations`, which lists the harness
// conversations of a session for `vmono open --resume`.
func newConversationsCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "conversations [pkg[/session]] [--json]",
		Short: "List the harness conversations of a session",
		Long: "List the harness conversations of a session, the one seen last first.\n" +
			"Resume one with `vmono open PACKAGE/SESSION --resume ID`; the ID shown is enough.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := loadCore()
			if err != nil {
				return err
			}
			s, err := c.ResolveSession(packageArg(args))
			if err != nil {
				return err
			}
			list := c.ListConversations(s)
			out := cmd.OutOrStdout()
			if asJSON {
				return printJSON(out, list)
			}
			if len(list.Conversations) == 0 {
				fprintf(out, "no conversations yet\n")
			} else {
				tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "ID\tHARNESS\tTITLE\tBEGAN AS\tSTARTED\tLAST SEEN")
				for _, conv := range list.Conversations {
					fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", c.ShortID(s, conv.ID), conv.Harness,
						cmp.Or(conv.Title, "-"), cmp.Or(conv.Source, "-"), localTime(conv.Started), localTime(conv.LastSeen))
				}
				if err := tw.Flush(); err != nil {
					return err
				}
			}
			if list.Note != "" {
				fprintf(out, "%s\n", list.Note)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "output JSON")
	return cmd
}

// localTime formats a time for a table.
func localTime(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }
