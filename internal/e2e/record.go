package e2e

// Record is what a driver reports for one file of a [Plan], as one line of JSON.
// Positions and ranges are in LSP terms, converted back from the editor's own
// types where the editor has them, so that every driver writes the same record
// for the same server responses.
type Record struct {
	// Formatted is the editor's text for the file after it applied the edits
	// that textDocument/formatting returned, or nil when formatting failed.
	Formatted *string `json:"formatted"`
	// Path is the file's path from its [FilePlan].
	Path string `json:"path"`
	// Diagnostics are the diagnostics the server published for the file.
	Diagnostics []Diagnostic `json:"diagnostics"`
	// Probes has a result for each probe of the file, in plan order.
	Probes []ProbeResult `json:"probes"`
	// Errors describe requests that failed or timed out, and server exits.
	Errors []string `json:"errors"`
	// PublishMillis is how long the diagnostics took to arrive after the file opened.
	PublishMillis int64 `json:"publishMillis"`
	// Attached reports whether the editor started terragrunt-ls for the file.
	// A driver records nothing else for a file it did not attach to.
	Attached bool `json:"attached"`
	// Published reports whether the server published diagnostics for the file
	// before the driver's deadline.
	Published bool `json:"published"`
}

// ProbeResult is the server's responses at one [Probe].
type ProbeResult struct {
	Hover         *string    `json:"hover"`
	PrepareRename *Range     `json:"prepareRename"`
	Definition    []Location `json:"definition"`
	References    []Location `json:"references"`
	Rename        []Edit     `json:"rename"`
	Completion    []string   `json:"completion"`
	Position
}

// Position is a zero-based LSP position, with Character in UTF-16 code units.
type Position struct {
	Line      uint32 `json:"line"`
	Character uint32 `json:"character"`
}

// Range is an LSP range.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Location is a range in the file at URI.
type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

// Edit replaces Range in the file at URI with NewText.
type Edit struct {
	URI     string `json:"uri"`
	NewText string `json:"newText"`
	Range   Range  `json:"range"`
}

// Diagnostic is an LSP diagnostic.
type Diagnostic struct {
	Source   string `json:"source"`
	Message  string `json:"message"`
	Range    Range  `json:"range"`
	Severity int    `json:"severity"`
}

// SeverityError is the [Diagnostic.Severity] of an error.
const SeverityError = 1
