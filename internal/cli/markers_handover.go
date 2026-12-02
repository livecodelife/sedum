// sedum:anchor:header

package cli

// sedum:anchor:imports
// sedum:addImport {"v":2,"tier":"owned","record":"prov-2026-5a11cb96","gen":"sha256:5c1192ccb7e82651d55d3a2ff8f4369664ef42852499014faa10524b6767b228","pkg":"sha256:d6a9443c14d82b7bdf19bb96637f957fd44ad9bfbe8f167c97e6f7699c8b830f","id":{"file":"internal/cli/markers_handover.go","path":"github.com/spf13/cobra"},"kwargs":"sha256:fda978d0c210b46c6fd1af6c8d0daa9aac038da8c72c42d857de46c21999cfff","body":"sha256:f361c02d0f8e1999cf3fb715393e16310eeec9debd5aaa13936af7617e2b46aa"}
import "github.com/spf13/cobra"

// /sedum:addImport
// sedum:addImport {"v":2,"tier":"owned","record":"prov-2026-5a11cb96","gen":"sha256:5c1192ccb7e82651d55d3a2ff8f4369664ef42852499014faa10524b6767b228","pkg":"sha256:d6a9443c14d82b7bdf19bb96637f957fd44ad9bfbe8f167c97e6f7699c8b830f","id":{"file":"internal/cli/markers_handover.go","path":"github.com/livecodelife/sedum/internal/pipeline"},"kwargs":"sha256:3cdc78435cb7da5a2d8d6ee78cfa73aec0fe69acb28a2346ec05f26c8204acae","body":"sha256:4dfadc322ca3e8f8dc06b68db404b84dcb9cf1254d835d4ed3eedc1206db5fe8"}
import "github.com/livecodelife/sedum/internal/pipeline"

// /sedum:addImport
// sedum:addImport {"v":2,"tier":"owned","record":"prov-2026-e75ab522","gen":"sha256:b7d3fb4be9b8d1d84d13a6ee54b9ea99859db272e0a900ca2b1553d968c86332","pkg":"sha256:d6a9443c14d82b7bdf19bb96637f957fd44ad9bfbe8f167c97e6f7699c8b830f","id":{"file":"internal/cli/markers_handover.go","path":"fmt"},"kwargs":"sha256:c057b38f5aa85e8ebe27865c8fa9e9996090a39a91ad737c0a91560d1e9534b9","body":"sha256:bcbac51883cbf8064e9196b371cb880cee429866652447ad557533d817857609"}
import "fmt"

// /sedum:addImport
// sedum:addImport {"v":2,"tier":"owned","record":"prov-2026-e75ab522","gen":"sha256:b7d3fb4be9b8d1d84d13a6ee54b9ea99859db272e0a900ca2b1553d968c86332","pkg":"sha256:d6a9443c14d82b7bdf19bb96637f957fd44ad9bfbe8f167c97e6f7699c8b830f","id":{"file":"internal/cli/markers_handover.go","path":"io"},"kwargs":"sha256:f14907d20d0bff55d1867f646252495fd9152d833bd40e6266a5fd3b7286f241","body":"sha256:ef8e8abf4ef5ee40a19dc85b49bf09c5df1fe32abfe834e0ab4c2175baf80ddf"}
import "io"

// /sedum:addImport

// sedum:anchor:decls
// sedum:setFunction {"v":2,"tier":"owned","record":"prov-2026-5a11cb96","gen":"sha256:5c1192ccb7e82651d55d3a2ff8f4369664ef42852499014faa10524b6767b228","pkg":"sha256:6589611adfb6618a7920e43f951a79901428192ea95c1084fde9f222aecd9537","id":{"file":"internal/cli/markers_handover.go","name":"newMarkersHandoverCommand"},"kwargs":"sha256:2dc5ec1fc1acdf09614de56d593a6e3537002aa1e39b10dea5ee841a90e9fb06","body":"sha256:df0780bdbed76d2b32e4b70a45d227dea6ef423a838eada30d549bc2380be2fa"}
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
		Long:  "Handover moves the ownership of the named regions with no model call. No region's text changes. A region is named as <file>:<name>. Running it twice changes nothing.",
		Args:  cobra.NoArgs,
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
	cmd.Flags().StringVar(&generators, "generators", "", "generators file")
	cmd.Flags().StringVar(&records, "records", "", "records file")
	cmd.Flags().StringVar(&from, "from", "", "record to hand regions from")
	cmd.Flags().StringVar(&to, "to", "", "record to hand regions to")
	cmd.Flags().StringArrayVar(&regions, "region", nil, "region as <file>:<name>")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report the handover without writing")
	cmd.Flags().StringArrayVar(&vars, "var", nil, "variable as name=value")
	cmd.Flags().StringVar(&output, "output", defaultOutput, "output path")
	mustMarkRequired(cmd, "generators", "records", "from", "to", "region")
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
