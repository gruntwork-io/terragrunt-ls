package rpc_test

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
	"terragrunt-ls/internal/rpc"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type EncodingExample struct {
	Testing bool
}

func TestEncode(t *testing.T) {
	t.Parallel()

	expected := "Content-Length: 16\r\n\r\n{\"Testing\":true}"

	assert.Equal(t, expected, rpc.EncodeMessage(EncodingExample{Testing: true}))
}

func TestDecode(t *testing.T) {
	t.Parallel()

	incomingMessage := "Content-Length: 15\r\n\r\n{\"Method\":\"hi\"}"

	method, content, err := rpc.DecodeMessage([]byte(incomingMessage))
	require.NoError(t, err)

	assert.Len(t, content, 15)
	assert.Equal(t, "hi", method)
}

// TestNewScanner tests that NewScanner reads messages larger than bufio's default token limit, and stops at a message
// larger than the size it was given.
func TestNewScanner(t *testing.T) {
	t.Parallel()

	frame := func(body string) string {
		return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
	}

	// The header of a 100-byte body is 23 bytes long.
	const maxSize = 123

	// The header makes this message longer than bufio's default token limit.
	big := frame(strings.Repeat("a", bufio.MaxScanTokenSize))

	tc := []struct {
		expectedErr    error
		name           string
		messages       []string
		expectedTokens []string
		maxSize        int
	}{
		{
			name:           "message over bufio's default token limit",
			maxSize:        rpc.MaxMessageSize,
			messages:       []string{big, frame("{}")},
			expectedTokens: []string{big, frame("{}")},
		},
		{
			name:           "message of the maximum size",
			maxSize:        maxSize,
			messages:       []string{frame(strings.Repeat("a", 100))},
			expectedTokens: []string{frame(strings.Repeat("a", 100))},
		},
		{
			name:           "message one byte over the maximum size",
			maxSize:        maxSize,
			messages:       []string{frame("{}"), frame(strings.Repeat("a", 101)), frame("{}")},
			expectedTokens: []string{frame("{}")},
			expectedErr:    bufio.ErrTooLong,
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			scanner := rpc.NewScanner(strings.NewReader(strings.Join(tt.messages, "")), tt.maxSize)

			var tokens []string
			for scanner.Scan() {
				tokens = append(tokens, scanner.Text())
			}

			assert.Equal(t, tt.expectedTokens, tokens)

			if tt.expectedErr != nil {
				require.ErrorIs(t, scanner.Err(), tt.expectedErr)

				return
			}

			require.NoError(t, scanner.Err())
		})
	}
}

// TestSplit tests that Split returns one whole message at a time and rejects a malformed header.
func TestSplit(t *testing.T) {
	t.Parallel()

	tc := []struct {
		expectedErr     error
		name            string
		data            string
		expectedToken   string
		expectedAdvance int
	}{
		{
			name:            "complete message",
			data:            "Content-Length: 2\r\n\r\n{}",
			expectedAdvance: 23,
			expectedToken:   "Content-Length: 2\r\n\r\n{}",
		},
		{
			name:            "first of two messages",
			data:            "Content-Length: 2\r\n\r\n{}Content-Length: 2\r\n\r\n[]",
			expectedAdvance: 23,
			expectedToken:   "Content-Length: 2\r\n\r\n{}",
		},
		{
			name:            "Content-Type after Content-Length",
			data:            "Content-Length: 2\r\nContent-Type: application/vscode-jsonrpc; charset=utf-8\r\n\r\n{}",
			expectedAdvance: 80,
			expectedToken:   "Content-Length: 2\r\nContent-Type: application/vscode-jsonrpc; charset=utf-8\r\n\r\n{}",
		},
		{
			name:            "Content-Type before Content-Length",
			data:            "Content-Type: application/vscode-jsonrpc; charset=utf-8\r\nContent-Length: 2\r\n\r\n{}",
			expectedAdvance: 80,
			expectedToken:   "Content-Type: application/vscode-jsonrpc; charset=utf-8\r\nContent-Length: 2\r\n\r\n{}",
		},
		{
			name:            "repeated Content-Length with the same value",
			data:            "Content-Length: 2\r\nContent-Length: 2\r\n\r\n{}",
			expectedAdvance: 42,
			expectedToken:   "Content-Length: 2\r\nContent-Length: 2\r\n\r\n{}",
		},
		{
			name:            "spaces around the Content-Length value",
			data:            "Content-Length:  2 \r\n\r\n{}",
			expectedAdvance: 25,
			expectedToken:   "Content-Length:  2 \r\n\r\n{}",
		},
		{
			name: "body not fully read yet",
			data: "Content-Length: 5\r\n\r\n{}",
		},
		{
			name: "header not fully read yet",
			data: "Content-Length: 2\r\n",
		},
		{
			name:        "header shorter than Content-Length",
			data:        "X\r\n\r\n{}",
			expectedErr: rpc.MissingContentLengthError{Header: "X"},
		},
		{
			name:        "empty header",
			data:        "\r\n\r\n",
			expectedErr: rpc.MissingContentLengthError{Header: ""},
		},
		{
			name:        "header without Content-Length",
			data:        "Content-Type: application/vscode-jsonrpc\r\n\r\n{}",
			expectedErr: rpc.MissingContentLengthError{Header: "Content-Type: application/vscode-jsonrpc"},
		},
		{
			name:        "conflicting Content-Length fields",
			data:        "Content-Length: 2\r\nContent-Length: 15\r\n\r\n{}",
			expectedErr: rpc.ConflictingContentLengthError{ContentLength: 2, OtherContentLength: 15},
		},
		{
			name:        "Content-Length that is not a number",
			data:        "Content-Length: two\r\n\r\n{}",
			expectedErr: strconv.ErrSyntax,
		},
		{
			name:        "negative Content-Length",
			data:        "Content-Length: -100\r\n\r\n{}",
			expectedErr: rpc.NegativeContentLengthError{ContentLength: -100},
		},
		{
			name:        "Content-Length that points inside the header",
			data:        "Content-Length: -4\r\n\r\n{}",
			expectedErr: rpc.NegativeContentLengthError{ContentLength: -4},
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			advance, token, err := rpc.Split([]byte(tt.data), false)
			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expectedAdvance, advance)
			assert.Equal(t, tt.expectedToken, string(token))
		})
	}
}

// TestDecodeMessage tests that DecodeMessage reads the method and body, and rejects a malformed message.
func TestDecodeMessage(t *testing.T) {
	t.Parallel()

	tc := []struct {
		expectedErr     error
		name            string
		msg             string
		expectedMethod  string
		expectedContent string
	}{
		{
			name: "Content-Type header",
			msg: "Content-Length: 15\r\nContent-Type: application/vscode-jsonrpc; " +
				"charset=utf-8\r\n\r\n{\"method\":\"hi\"}",
			expectedMethod:  "hi",
			expectedContent: "{\"method\":\"hi\"}",
		},
		{
			name:        "header without Content-Length",
			msg:         "X\r\n\r\n{}",
			expectedErr: rpc.MissingContentLengthError{Header: "X"},
		},
		{
			name:        "body shorter than Content-Length",
			msg:         "Content-Length: 10\r\n\r\n{}",
			expectedErr: rpc.TruncatedBodyError{ContentLength: 10, BodyLength: 2},
		},
	}

	for _, tt := range tc {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			method, content, err := rpc.DecodeMessage([]byte(tt.msg))
			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				assert.Empty(t, method)
				assert.Nil(t, content)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expectedMethod, method)
			assert.Equal(t, tt.expectedContent, string(content))
		})
	}
}
