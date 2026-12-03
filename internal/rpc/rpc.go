// Package rpc provides the logic for encoding and decoding messages
// sent between the Terragrunt Language Server and the LSP client.
package rpc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"

	"go.lsp.dev/protocol"
)

const contentLengthPrefix = "Content-Length: "

// MaxMessageSize is the largest LSP message, header and body together, that the server reads.
//
// A didOpen or didChange message has the whole text of a document, so this also limits the size of a file the server
// can open.
const MaxMessageSize = 64 << 20

// EncodeMessage returns msg as a framed LSP message.
//
// Panics when msg cannot be marshaled.
func EncodeMessage(msg any) string {
	// encoding/json renders protocol.Optional as an empty object.
	content, err := protocol.Marshal(msg)
	if err != nil {
		panic(err)
	}

	return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(content), content)
}

type BaseMessage struct {
	Method string `json:"method"`
}

// DecodeMessage returns the method and the JSON body of one framed LSP message.
func DecodeMessage(msg []byte) (string, []byte, error) {
	header, content, found := bytes.Cut(msg, []byte{'\r', '\n', '\r', '\n'})
	if !found {
		return "", nil, errors.New("did not find separator")
	}

	contentLength, err := parseContentLength(header)
	if err != nil {
		return "", nil, err
	}

	if len(content) < contentLength {
		return "", nil, TruncatedBodyError{ContentLength: contentLength, BodyLength: len(content)}
	}

	var baseMessage BaseMessage
	if err := json.Unmarshal(content[:contentLength], &baseMessage); err != nil {
		return "", nil, err
	}

	return baseMessage.Method, content[:contentLength], nil
}

// NewScanner returns a scanner that reads one framed LSP message from r per token, with [Split].
//
// Scan stops with [bufio.ErrTooLong] at a message larger than maxSize bytes.
func NewScanner(r io.Reader, maxSize int) *bufio.Scanner {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, maxSize)
	scanner.Split(Split)

	return scanner
}

// Split is a bufio.SplitFunc that splits on the Content-Length header.
//
// This is used to split the headers from the payload in LSP requests.
func Split(data []byte, _ bool) (advance int, token []byte, err error) {
	header, content, found := bytes.Cut(data, []byte{'\r', '\n', '\r', '\n'})
	if !found {
		return 0, nil, nil
	}

	contentLength, err := parseContentLength(header)
	if err != nil {
		return 0, nil, err
	}

	if len(content) < contentLength {
		return 0, nil, nil
	}

	const lenOfTwoRNs = 4

	totalLength := len(header) + lenOfTwoRNs + contentLength

	return totalLength, data[:totalLength], nil
}

// parseContentLength reads the body length from the `Content-Length: <number>` fields of a header.
func parseContentLength(header []byte) (int, error) {
	contentLength, seen := 0, false

	for field := range bytes.SplitSeq(header, []byte{'\r', '\n'}) {
		contentLengthBytes, found := bytes.CutPrefix(field, []byte(contentLengthPrefix))
		if !found {
			continue
		}

		fieldLength, err := strconv.Atoi(string(bytes.TrimSpace(contentLengthBytes)))
		if err != nil {
			return 0, err
		}

		if fieldLength < 0 {
			return 0, NegativeContentLengthError{ContentLength: fieldLength}
		}

		if seen && fieldLength != contentLength {
			return 0, ConflictingContentLengthError{ContentLength: contentLength, OtherContentLength: fieldLength}
		}

		contentLength, seen = fieldLength, true
	}

	if !seen {
		return 0, MissingContentLengthError{Header: string(header)}
	}

	return contentLength, nil
}
