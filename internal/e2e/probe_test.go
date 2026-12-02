package e2e_test

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"terragrunt-ls/internal/e2e"

	"github.com/hashicorp/hcl/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProbes(t *testing.T) {
	t.Parallel()

	symbol := []e2e.Op{e2e.OpHover, e2e.OpDefinition, e2e.OpReferences, e2e.OpRename}

	tests := []struct {
		name string
		src  string
		want []e2e.Probe
	}{
		{
			name: "attribute with a traversal",
			src:  "inputs = local.x\n",
			want: []e2e.Probe{
				{Line: 0, Character: 0, Ops: symbol},
				{Line: 0, Character: 1, Ops: []e2e.Op{e2e.OpCompletion}},
				{Line: 0, Character: 9, Ops: symbol},
				{Line: 0, Character: 15, Ops: append([]e2e.Op{e2e.OpCompletion}, symbol...), TriggerCharacter: "."},
			},
		},
		{
			name: "quoted string",
			src:  "include \"root\" {\n  path = \"a\"\n}\n",
			want: []e2e.Probe{
				{Line: 0, Character: 0, Ops: symbol},
				{Line: 0, Character: 1, Ops: []e2e.Op{e2e.OpCompletion}},
				{Line: 0, Character: 9, Ops: symbol},
				{Line: 1, Character: 2, Ops: symbol},
				{Line: 1, Character: 3, Ops: []e2e.Op{e2e.OpCompletion}},
				{Line: 1, Character: 10, Ops: symbol},
			},
		},
		{
			name: "identifier after a line comment starts its line",
			src:  "# note\nterraform {}\n",
			want: []e2e.Probe{
				{Line: 1, Character: 0, Ops: symbol},
				{Line: 1, Character: 1, Ops: []e2e.Op{e2e.OpCompletion}},
			},
		},
		{
			name: "characters count UTF-16 code units",
			src:  "x = \"😀\" + local.y\n",
			want: []e2e.Probe{
				{Line: 0, Character: 0, Ops: symbol},
				{Line: 0, Character: 1, Ops: []e2e.Op{e2e.OpCompletion}},
				{Line: 0, Character: 5, Ops: symbol},
				{Line: 0, Character: 11, Ops: symbol},
				{Line: 0, Character: 17, Ops: append([]e2e.Op{e2e.OpCompletion}, symbol...), TriggerCharacter: "."},
			},
		},
		{
			name: "identifier that starts with a character outside the BMP",
			src:  "𝑥 = 1\n",
			want: []e2e.Probe{
				{Line: 0, Character: 0, Ops: symbol},
				{Line: 0, Character: 2, Ops: []e2e.Op{e2e.OpCompletion}},
			},
		},
		{
			name: "file that does not parse",
			src:  "locals {\n  a = \n",
			want: []e2e.Probe{
				{Line: 0, Character: 0, Ops: symbol},
				{Line: 0, Character: 1, Ops: []e2e.Op{e2e.OpCompletion}},
				{Line: 1, Character: 2, Ops: symbol},
				{Line: 1, Character: 3, Ops: []e2e.Op{e2e.OpCompletion}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := e2e.Probes("terragrunt.hcl", []byte(tt.src))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewPlanShards(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"a/terragrunt.hcl": {Data: []byte("x = 1\n")},
		"b/root.hcl":       {Data: []byte("y = 2\n")},
		"b/notes.txt":      {Data: []byte("not hcl")},
		"c/terragrunt.hcl": {Data: []byte("z = 3\n")},
	}

	paths := func(p e2e.Plan) []string {
		out := make([]string, 0, len(p.Files))
		for _, f := range p.Files {
			out = append(out, f.Path)
		}

		return out
	}

	whole, err := e2e.NewPlan(fsys, "/root", 1, 1)
	require.NoError(t, err)
	assert.Equal(t, "/root", whole.Root)
	assert.Equal(t, []string{"a/terragrunt.hcl", "b/root.hcl", "c/terragrunt.hcl"}, paths(whole))
	assert.NotEmpty(t, whole.Files[0].Probes)

	first, err := e2e.NewPlan(fsys, "/root", 1, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"a/terragrunt.hcl", "c/terragrunt.hcl"}, paths(first))

	second, err := e2e.NewPlan(fsys, "/root", 2, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"b/root.hcl"}, paths(second))
}

func TestNewPlanInvalidShard(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		shard, shards int
	}{
		{name: "no shards", shard: 1, shards: 0},
		{name: "shard zero", shard: 0, shards: 4},
		{name: "shard past the last", shard: 5, shards: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := e2e.NewPlan(fstest.MapFS{}, "/root", tt.shard, tt.shards)
			require.ErrorIs(t, err, e2e.ErrShard)
		})
	}
}

func TestNewPlanUnreadableFile(t *testing.T) {
	t.Parallel()

	fsys := unreadableFS{MapFS: fstest.MapFS{"terragrunt.hcl": {Data: []byte("x = 1\n")}}}

	_, err := e2e.NewPlan(fsys, "/root", 1, 1)
	require.ErrorIs(t, err, fs.ErrPermission)
}

func TestProbesLexError(t *testing.T) {
	t.Parallel()

	src := []byte("x = 1\n`\ny = local.z\n")

	probes, err := e2e.Probes("terragrunt.hcl", src)

	var diags hcl.Diagnostics
	require.ErrorAs(t, err, &diags)
	assert.True(t, diags.HasErrors())
	assert.Contains(t, probes, e2e.Probe{Line: 2, Character: 4, Ops: []e2e.Op{
		e2e.OpHover, e2e.OpDefinition, e2e.OpReferences, e2e.OpRename,
	}}, "the identifiers after the bad character still get probes")

	plan, err := e2e.NewPlan(fstest.MapFS{"terragrunt.hcl": {Data: src}}, "/root", 1, 1)
	require.NoError(t, err)
	assert.NotEmpty(t, plan.Files[0].LexError)
	assert.Equal(t, probes, plan.Files[0].Probes)
}

// unreadableFS lists the files of MapFS but cannot read any of them.
type unreadableFS struct {
	fstest.MapFS
}

func (unreadableFS) ReadFile(string) ([]byte, error) {
	return nil, fs.ErrPermission
}
