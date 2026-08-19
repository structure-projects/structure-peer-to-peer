package p2papi

import (
	"encoding/json"
	"io"
)

// Response is the single envelope every `--json` command emits. One shape means a
// consumer writes one parser instead of one per subcommand.
type Response struct {
	APIVersion string     `json:"apiVersion"`
	OK         bool       `json:"ok"`
	Data       any        `json:"data,omitempty"`
	Error      *ErrorBody `json:"error,omitempty"`
}

// ErrorBody carries a stable machine code alongside the human message, so a UI can
// branch on Code and still show Message verbatim.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error codes. These are part of the contract: add to this list, never repurpose.
const (
	CodeNeedsRoot      = "needs_root"
	CodeInvalidConfig  = "invalid_config"
	CodeMissingAuthKey = "missing_auth_key"
	CodeKeyExpired     = "key_expired"
	CodeNotImplemented = "not_implemented"
	CodeNotRunning     = "not_running"
	CodeBinaryNotFound = "binary_not_found"
	CodeDaemonFailed   = "daemon_failed"
	CodeInternal       = "internal"
)

func Success(data any) Response {
	return Response{APIVersion: APIVersion, OK: true, Data: data}
}

func Failure(code, message string) Response {
	return Response{APIVersion: APIVersion, Error: &ErrorBody{Code: code, Message: message}}
}

// Encode writes the envelope as a single indented document with a trailing
// newline, which keeps `jq` and shell pipelines happy.
func (r Response) Encode(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}
