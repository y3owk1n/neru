// Package ipcschema renders the JSON Schema for the IPC wire format from the
// Go types the daemon encodes. docs/reference/ipc.md has the contract.
//
// The walk follows encoding/json rules. A field without omitempty is always
// present, and a pointer without it may be null. Replies allow unlisted keys
// (clients ignore them). Requests refuse them, as the daemon does.
//
// `just genschema` writes [Render] to schemas/ipc.schema.json. A guardrail in
// internal/architecture fails when the committed file is stale.
package ipcschema
