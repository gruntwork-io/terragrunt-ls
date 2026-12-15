package logger_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"terragrunt-ls/internal/logger"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLoggerWithoutFileWritesToStderr(t *testing.T) {
	t.Parallel()

	l := logger.NewLogger("", slog.LevelError)

	assert.Equal(t, os.Stderr, l.Writer())
	require.NoError(t, l.Close())
}

func TestNewLoggerWithFileWritesToTheFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "terragrunt-ls.log")

	l := logger.NewLogger(path, slog.LevelInfo)

	_, err := l.Writer().Write([]byte("entry\n"))
	require.NoError(t, err)
	require.NoError(t, l.Close())

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "entry\n", string(content))
}
