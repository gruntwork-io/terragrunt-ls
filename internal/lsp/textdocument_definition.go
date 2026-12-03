package lsp

import "go.lsp.dev/protocol"

type DefinitionRequest struct {
	Params protocol.DefinitionParams `json:"params"`
	Request
}

// DefinitionResponse is the response to a textDocument/definition request.
//
// A nil Result is sent as a JSON null, which tells the client there is no definition.
type DefinitionResponse struct {
	Result *protocol.Location `json:"result"`
	Response
}
