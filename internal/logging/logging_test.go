package logging

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"
)

func TestNewLevels(t *testing.T) {
	tests := []struct {
		name            string
		verbose, quiet  bool
		debugEnabled    bool
		infoEnabled     bool
		warningsEnabled bool
	}{
		{name: "default", infoEnabled: true, warningsEnabled: true},
		{name: "verbose", verbose: true, debugEnabled: true, infoEnabled: true, warningsEnabled: true},
		// --json sets quiet so log lines can never contaminate stdout's JSON.
		{name: "quiet", quiet: true, warningsEnabled: true},
		{name: "quiet beats verbose", verbose: true, quiet: true, warningsEnabled: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			logger := New("stp2p", tc.verbose, tc.quiet)
			require.NotNil(t, logger)

			core := logger.Core()
			assert.Equal(t, tc.debugEnabled, core.Enabled(zapcore.DebugLevel))
			assert.Equal(t, tc.infoEnabled, core.Enabled(zapcore.InfoLevel))
			assert.Equal(t, tc.warningsEnabled, core.Enabled(zapcore.WarnLevel))
		})
	}
}

func TestNewIsNamed(t *testing.T) {
	logger := New("supervisor", false, false)
	assert.Equal(t, "supervisor", logger.Name())
}
