package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/livecodelife/sedum/internal/pipeline"
)

// newMarkersHandoverCommand builds the markers handover command: it moves the
// ownership of named regions from one record to another, with no model and no
// change to a region's text.
func newMarkersHandoverCommand() *cobra.Command {
	var (
		generators, records, output, from, to string
		regions, vars                         []string
		dryRun                                bool
	)

	cmd := &cobra.Command{
		Use:   "handover",
		Short: "Hand regions from one record to another",
		Long: `Moves the ownership of the named regions from --from to --to with no model
call and no change to a region's text. Each region's marker is rewritten to name
the new record and its current gen, and the region's entry and invocation move
from the old record's recording to the new one's, which is created when it does
not exist.

A region is named <file>:<name>, where name is the function, type or method
name (Receiver.Method for a method), or an import path. Nothing is written
unless every region is owned by --from, unedited, inside the scope of --to, and
a replay of the two resulting recordings reproduces every touched file byte for
byte. A region --to already owns is reported and left. Running it twice changes
nothing.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			variables, err := parseVars(vars)
			if err != nil {
				return err
			}
			report, err := pipeline.Handover(pipeline.HandoverConfig{
				Generators: generators,
				Records:    records,
				Output:     output,
				From:       from,
				To:         to,
				Regions:    regions,
				Variables:  variables,
				DryRun:     dryRun,
			})
			if err != nil {
				return err
			}
			return printHandover(cmd.OutOrStdout(), report, dryRun)
		},
	}

	f := cmd.Flags()
	f.StringVar(&generators, "generators", "", "Generators directory. Required.")
	f.StringVar(&records, "records", "", "Provenance records directory. Required.")
	f.StringVar(&output, "output", defaultOutput, "Output directory.")
	f.StringVar(&from, "from", "", "The record that owns the regions now. Required.")
	f.StringVar(&to, "to", "", "The record that takes them over. Required.")
	f.StringArrayVar(&regions, "region", nil, "A region to hand over, as <file>:<name>. Repeatable; at least one.")
	f.BoolVar(&dryRun, "dry-run", false, "Verify and report, write nothing.")
	f.StringArrayVar(&vars, "var", nil, "Bind a variable a generator package declares, as name=value. Repeatable.")

	mustMarkRequired(cmd, "generators", "records", "from", "to", "region")
	return cmd
}

// printHandover prints a handover's report: the regions moved, then the ones
// already owned by the new record.
func printHandover(out io.Writer, report *pipeline.HandoverReport, dryRun bool) error {
	verb := "handed over"
	if dryRun {
		fmt.Fprintln(out, "dry run: nothing is written")
		verb = "would hand over"
	}
	for _, n := range report.Moved {
		fmt.Fprintf(out, "%s %s:%s  %s\n", verb, n.Path, n.Name, label(n.Action, n.Variant))
	}
	for _, n := range report.Unchanged {
		fmt.Fprintf(out, "left %s:%s  %s: %s\n", n.Path, n.Name, label(n.Action, n.Variant), n.Why)
	}
	fmt.Fprintf(out, "%d regions %s, %d already owned, %d files, %d recordings\n",
		len(report.Moved), verb, len(report.Unchanged), len(report.Files), len(report.Recordings))
	return nil
}
