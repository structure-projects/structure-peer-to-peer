package p2papi

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSuccessEnvelope(t *testing.T) {
	data, err := json.Marshal(Success(&Status{BackendState: "Running", Connected: true}))
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(data, &decoded))

	assert.Equal(t, APIVersion, decoded["apiVersion"])
	assert.Equal(t, true, decoded["ok"])
	assert.NotContains(t, decoded, "error", "a success must not carry an error body")
}

func TestFailureEnvelope(t *testing.T) {
	data, err := json.Marshal(Failure(CodeNeedsRoot, "this command must run as root"))
	require.NoError(t, err)

	var decoded struct {
		APIVersion string     `json:"apiVersion"`
		OK         bool       `json:"ok"`
		Data       any        `json:"data"`
		Error      *ErrorBody `json:"error"`
	}
	require.NoError(t, json.Unmarshal(data, &decoded))

	assert.Equal(t, APIVersion, decoded.APIVersion)
	assert.False(t, decoded.OK)
	assert.Nil(t, decoded.Data)
	require.NotNil(t, decoded.Error)
	assert.Equal(t, CodeNeedsRoot, decoded.Error.Code)
}

// Shell consumers pipe this straight into jq, so the output must be one document
// terminated by a newline.
func TestEncodeWritesOneIndentedDocument(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, Success(map[string]string{"ipv4": "100.64.0.7"}).Encode(&buf))

	out := buf.String()
	assert.True(t, strings.HasSuffix(out, "}\n"))
	assert.Contains(t, out, "\n  \"ok\": true")
	assert.Equal(t, 1, strings.Count(out, "\"apiVersion\""))
}

// Omitting empty fields keeps a stopped node's status readable, but the fields a
// consumer branches on must always be present.
func TestStatusKeepsDecisionFieldsEvenWhenEmpty(t *testing.T) {
	data, err := json.Marshal(&Status{})
	require.NoError(t, err)

	for _, key := range []string{"mode", "loginServer", "daemonRunning", "socket", "backendState", "connected"} {
		assert.Contains(t, string(data), "\""+key+"\"", "%s must not be omitempty", key)
	}
	assert.NotContains(t, string(data), "\"peers\"")
	assert.NotContains(t, string(data), "\"pid\"")
}
