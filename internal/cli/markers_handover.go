// sedum:anchor:header

package cli

// sedum:anchor:imports
// sedum:addImport {"v":2,"tier":"owned","record":"prov-2026-5a11cb96","gen":"sha256:3cabaf21d64c31d9d34710fe15c37e601be287ef0b61e8ce5464f4eb30e9dbcc","pkg":"sha256:d6a9443c14d82b7bdf19bb96637f957fd44ad9bfbe8f167c97e6f7699c8b830f","id":{"file":"internal/cli/markers_handover.go","path":"github.com/spf13/cobra"},"kwargs":"sha256:fda978d0c210b46c6fd1af6c8d0daa9aac038da8c72c42d857de46c21999cfff","body":"sha256:f361c02d0f8e1999cf3fb715393e16310eeec9debd5aaa13936af7617e2b46aa"}
import "github.com/spf13/cobra"

// /sedum:addImport
// sedum:addImport {"v":2,"tier":"owned","record":"prov-2026-5a11cb96","gen":"sha256:3cabaf21d64c31d9d34710fe15c37e601be287ef0b61e8ce5464f4eb30e9dbcc","pkg":"sha256:d6a9443c14d82b7bdf19bb96637f957fd44ad9bfbe8f167c97e6f7699c8b830f","id":{"file":"internal/cli/markers_handover.go","path":"github.com/livecodelife/sedum/internal/pipeline"},"kwargs":"sha256:3cdc78435cb7da5a2d8d6ee78cfa73aec0fe69acb28a2346ec05f26c8204acae","body":"sha256:4dfadc322ca3e8f8dc06b68db404b84dcb9cf1254d835d4ed3eedc1206db5fe8"}
import "github.com/livecodelife/sedum/internal/pipeline"

// /sedum:addImport
// sedum:addImport {"v":2,"tier":"owned","record":"prov-2026-e75ab522","gen":"sha256:b7d3fb4be9b8d1d84d13a6ee54b9ea99859db272e0a900ca2b1553d968c86332","pkg":"sha256:d6a9443c14d82b7bdf19bb96637f957fd44ad9bfbe8f167c97e6f7699c8b830f","id":{"file":"internal/cli/markers_handover.go","path":"fmt"},"kwargs":"sha256:c057b38f5aa85e8ebe27865c8fa9e9996090a39a91ad737c0a91560d1e9534b9","body":"sha256:bcbac51883cbf8064e9196b371cb880cee429866652447ad557533d817857609"}
import "fmt"

// /sedum:addImport
// sedum:addImport {"v":2,"tier":"owned","record":"prov-2026-e75ab522","gen":"sha256:b7d3fb4be9b8d1d84d13a6ee54b9ea99859db272e0a900ca2b1553d968c86332","pkg":"sha256:d6a9443c14d82b7bdf19bb96637f957fd44ad9bfbe8f167c97e6f7699c8b830f","id":{"file":"internal/cli/markers_handover.go","path":"io"},"kwargs":"sha256:f14907d20d0bff55d1867f646252495fd9152d833bd40e6266a5fd3b7286f241","body":"sha256:ef8e8abf4ef5ee40a19dc85b49bf09c5df1fe32abfe834e0ab4c2175baf80ddf"}
import "io"

// /sedum:addImport

// sedum:anchor:decls
// sedum:setFunction {"v":2,"tier":"owned","record":"prov-2026-5a11cb96","gen":"sha256:3cabaf21d64c31d9d34710fe15c37e601be287ef0b61e8ce5464f4eb30e9dbcc","pkg":"sha256:6589611adfb6618a7920e43f951a79901428192ea95c1084fde9f222aecd9537","id":{"file":"internal/cli/markers_handover.go","name":"newMarkersHandoverCommand"},"kwargs":"sha256:a3ba45e6dae30ff20c46c9178165e6e34646acee5373beeb46b13c9b00ffa3ad","body":"sha256:ddff65f4457d56410f328448655b044905d16eec50493da1284b7c2841cca797"}
func newMarkersHandoverCommand() *cobra.Command {
	var (
		generators string
		records    string
		from       string
		to         string
		regions    []string
		dryRun     bool
		vars       []string
		output     string
	)
	cmd := &cobra.Command{
		Use:   "handover",
		Short: "Hand regions from one record to another",
		Long: `Handover moves the ownership of the named regions without regenerating any code.
No region's text changes.
A region is named as <file>:<name>.
Running it twice changes nothing.

Run handover once per new imprint after a record is split.
--to is given that imprint's id, and --region is given that imprint's region values.

Handover is for code that already carries markers. Code without markers is brought under Sedum with sedum adopt instead.

Try --dry-run first. The splitting steps are described in docs/SPLITTING.md.

Example:
	sedum markers handover --generators ./generators --records ./provenance --from <old-record> --to <new-record> --region <file>:<name>`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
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
	cmd.Flags().StringVar(&generators, "generators", "", "the generators directory")
	cmd.Flags().StringVar(&records, "records", "", "the provenance records directory")
	cmd.Flags().StringVar(&from, "from", "", "the record that owns the regions now")
	cmd.Flags().StringVar(&to, "to", "", "the record that takes them over")
	cmd.Flags().StringArrayVar(&regions, "region", nil, "a region to hand over, as <file>:<name>, repeatable")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "check and report, write nothing")
	cmd.Flags().StringArrayVar(&vars, "var", nil, "bind a generator-package variable as name=value, repeatable")
	cmd.Flags().StringVar(&output, "output", defaultOutput, "the project directory the files are read from and written to")
	mustMarkRequired(cmd, "generators")
	mustMarkRequired(cmd, "records")
	mustMarkRequired(cmd, "from")
	mustMarkRequired(cmd, "to")
	mustMarkRequired(cmd, "region")
	return cmd
}

// /sedum:setFunction
// sedum:setFunction {"v":2,"tier":"owned","record":"prov-2026-e75ab522","gen":"sha256:b7d3fb4be9b8d1d84d13a6ee54b9ea99859db272e0a900ca2b1553d968c86332","pkg":"sha256:6589611adfb6618a7920e43f951a79901428192ea95c1084fde9f222aecd9537","id":{"file":"internal/cli/markers_handover.go","name":"printHandover"},"kwargs":"sha256:dfe5c80b2845a645c4177508eb013f2ba978a60722db5cb79c90231b8029020b","body":"sha256:e371fc7faa3b6f03e6f0f7fff0ac523e5f39e51520ac2094ec1f62d46b065c0a"}
func printHandover(w io.Writer, r *pipeline.HandoverReport, dryRun bool) error {
	verb := "handed over"
	if dryRun {
		verb = "would hand over"
		fmt.Fprintln(w, "dry run: nothing is written")
	}
	for _, n := range r.Moved {
		fmt.Fprintf(w, "%s %s:%s  %s\n", verb, n.Path, n.Name, label(n.Action, n.Variant))
	}
	for _, n := range r.Unchanged {
		fmt.Fprintf(w, "left %s:%s  %s: %s\n", n.Path, n.Name, label(n.Action, n.Variant), n.Why)
	}
	fmt.Fprintf(w, "%d regions %s, %d already owned, %d files, %d recordings\n", len(r.Moved), verb, len(r.Unchanged), len(r.Files), len(r.Recordings))
	return nil
}

// /sedum:setFunction
