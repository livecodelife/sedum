# Splitting a record: handing its regions to the new records

When one record that governs several functions is split into per-function imprints (one imprint per function), the code already in the tree does not move. Every region's marker still names the old record, so `sedum grow --only <new imprint>` sees the region as "owned by <old record>; do not select" and selects nothing, and `sedum replay` finds no recording entry under the new record.

`sedum markers handover` is the one sanctioned way to move that ownership. Never edit a marker's `record`, `gen` or any hash by hand, and never edit a recording by hand: content addressing forbids it, and `grow --check` will report the region edited.

## The command

```
sedum markers handover --generators ./generators --records ./provenance \
  --from <old-record> --to <new-record> \
  --region <file>:<name> [--region <file>:<name>]... [--dry-run]
```

Run it once per new imprint, listing the regions that imprint now owns. A region is `<file>:<name>`: the function or type name, `Receiver.Method` for a method, or the import path for an import region (for example `internal/billing/invoice.go:ApplyDiscount`, `internal/billing/invoice.go:Invoice.Total` or `internal/billing/invoice.go:fmt`). Imports belong to the record that owns the import region, so hand them over with the function that needs them, or leave them with one owner.

Add `--dry-run` first: it runs every check and prints what would move, and writes nothing.

## What it does and refuses

For each region it rewrites the marker's `record` and `gen` through sedum's own marker code and moves the region's recording entry and invocation from the old record's recording to the new one's (created when it does not exist). The region's text, kwargs, `pkg` and body hashes do not change.

It writes nothing unless all of these hold: the new record exists, is not deprecated and authorizes the file; every region exists and is owned by `--from`; the old recording has an entry and invocation for each region; no region's text was edited by hand; and an in-memory replay of both recordings reproduces every touched file byte for byte. Any failure refuses the whole handover. A region `--to` already owns is reported as unchanged, so running the command twice changes nothing.

Afterwards `sedum replay --execute` is byte-identical and `sedum grow --check` reports the moved regions current under the new record.

## Handover, adopt or grow?

| Situation | Use |
|---|---|
| The code is already grown (it carries markers) and a record was split or its functions moved to other records | `sedum markers handover` |
| The code has no markers: a hand-written file, or code from before Sedum | `sedum adopt` (one record per file; a file several imprints govern is skipped as `ambiguous_imprint`, so adopt it under one record, then hand regions over) |
| The code carries v1 markers | `sedum markers migrate`, then handover if records are also split |
| A record's code should be written or rewritten by a model | `sedum grow --only <record>` (only after handover, for regions that exist) |
| A new capability with no region yet | `sedum grow --only <new imprint>`; no handover is needed |

## Order of work after a split

1. Split the records into per-function imprints and review them before generating anything.
2. Run `sedum markers handover --dry-run` for each new imprint, then without `--dry-run`.
3. Run `sedum replay --execute` and `sedum grow --check`; both must be clean and the diff empty.
4. Commit the changed markers and `.sedum/recordings/` files with the new records' tag.
5. From then on `sedum grow --only <new imprint>` regrows the moved regions.
