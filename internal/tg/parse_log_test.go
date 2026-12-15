package tg_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"

	"terragrunt-ls/internal/logger"
	"terragrunt-ls/internal/testutils"
	"terragrunt-ls/internal/tg"

	"github.com/gruntwork-io/terragrunt/pkg/venv"
	"github.com/stretchr/testify/require"
)

const unresolvedLocalUnit = `locals {
  a = local.missing
}
`

func TestParseTerragruntBufferLogsTerragruntEntriesAtTheLoggerLevel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		want  []string
		level slog.Level
	}{
		{name: "debug", level: slog.LevelDebug, want: []string{"debug", "error", "warn"}},
		{name: "info", level: slog.LevelInfo, want: []string{"error", "warn"}},
		{name: "warn", level: slog.LevelWarn, want: []string{"error", "warn"}},
		{name: "error", level: slog.LevelError, want: []string{"error"}},
		{name: "above error", level: slog.LevelError + 1, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := &levelLogger{Logger: slog.New(slog.DiscardHandler), level: tt.level}
			v := venv.MemVenv()
			filename := filepath.Join(testutils.WorkDir(t, v), "terragrunt.hcl")

			tg.ParseTerragruntBuffer(t.Context(), l, v, venv.Policy{}, filename, unresolvedLocalUnit)

			require.Equal(t, tt.want, entryLevels(t, &l.entries))
		})
	}
}

func TestParseTerragruntBufferWithAStderrLogger(t *testing.T) {
	t.Parallel()

	for _, level := range []slog.Level{slog.LevelWarn, slog.LevelError} {
		t.Run(level.String(), func(t *testing.T) {
			t.Parallel()

			l := logger.NewLogger("", level)

			v := venv.MemVenv()
			filename := filepath.Join(testutils.WorkDir(t, v), "terragrunt.hcl")

			require.NotPanics(t, func() {
				tg.ParseTerragruntBuffer(t.Context(), l, v, venv.Policy{}, filename, unresolvedLocalUnit)
			})
		})
	}
}

// levelLogger is a logger at level whose Terragrunt entries go to entries.
type levelLogger struct {
	*slog.Logger
	entries entryBuffer
	level   slog.Level
}

func (l *levelLogger) Close() error {
	return nil
}

func (l *levelLogger) Writer() io.WriteCloser {
	return &l.entries
}

func (l *levelLogger) Level() slog.Level {
	return l.level
}

type entryBuffer struct {
	bytes.Buffer
}

func (b *entryBuffer) Close() error {
	return nil
}

// entryLevels returns the distinct levels of the JSON log entries in b, sorted.
func entryLevels(t *testing.T, b *entryBuffer) []string {
	t.Helper()

	var levels []string

	scanner := bufio.NewScanner(&b.Buffer)
	for scanner.Scan() {
		var entry struct {
			Level string `json:"level"`
		}

		require.NoError(t, json.Unmarshal(scanner.Bytes(), &entry))

		if !slices.Contains(levels, entry.Level) {
			levels = append(levels, entry.Level)
		}
	}

	require.NoError(t, scanner.Err())
	slices.Sort(levels)

	return levels
}
