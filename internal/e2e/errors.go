package e2e

import "errors"

var (
	// ErrRequest is a request that failed or timed out in the editor, or a
	// server exit.
	ErrRequest = errors.New("request failed")
	// ErrNotPublished is a file the server published no diagnostics for.
	ErrNotPublished = errors.New("no diagnostics published")
	// ErrNotFile is a location whose URI is not a file that can be read, such as a directory.
	ErrNotFile = errors.New("location is not a readable file")
	// ErrOutOfRange is a range that does not fit the file it points into.
	ErrOutOfRange = errors.New("range out of bounds")
	// ErrEmptyHover is a hover with no text.
	ErrEmptyHover = errors.New("empty hover")
	// ErrDefinitionAtCursor is a definition whose range is empty and starts at
	// the position of the request, in the requested file. The server answers
	// null when there is no definition, which lets the editor say so.
	ErrDefinitionAtCursor = errors.New("definition at the cursor")
	// ErrRename is a rename edit that does not replace the name prepareRename
	// accepted with [RenameTo], or a rename that leaves that name unchanged.
	ErrRename = errors.New("bad rename edit")
	// ErrFormat is formatting that does not match terragrunt hcl fmt, which
	// formats with hclwrite.Format.
	ErrFormat = errors.New("formatting differs from hclwrite")
	// ErrLexUnreported is a file that HCL cannot lex and that has no error diagnostic.
	ErrLexUnreported = errors.New("no error diagnostic for a file that does not lex")
	// ErrShard is a shard outside 1 through the number of shards.
	ErrShard = errors.New("invalid shard")
)
