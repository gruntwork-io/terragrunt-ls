package e2e

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// NewPlan returns a plan that opens the .hcl files in fsys, in lexical order,
// with the root directory root. Shards count from 1: shard k of shards has the
// k-th file and every shards-th file after it, so shards 1 through shards cover
// every file once. A file that [Probes] cannot lex keeps the lexer's error in
// [FilePlan.LexError].
//
// Returns an error wrapping [ErrShard] when shard is not between 1 and shards,
// and an error when a file in the shard cannot be read.
func NewPlan(fsys fs.FS, root string, shard, shards int) (Plan, error) {
	if shard < 1 || shard > shards {
		return Plan{}, fmt.Errorf("%w: %d of %d", ErrShard, shard, shards)
	}

	plan := Plan{Root: root}
	index := 0

	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || !strings.HasSuffix(p, ".hcl") {
			return nil
		}

		index++
		if (index-1)%shards != shard-1 {
			return nil
		}

		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}

		file := FilePlan{Path: p}

		file.Probes, err = Probes(path.Base(p), src)
		if err != nil {
			file.LexError = err.Error()
		}

		plan.Files = append(plan.Files, file)

		return nil
	})

	return plan, err
}
