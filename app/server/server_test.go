package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestValidatePort exercises every branch of the port validation that guards
// NewServer. Port parsing is the only user-facing input the REST server
// validates up front, so each rejection reason is pinned to its sentinel error.
func TestValidatePort(t *testing.T) {
	scenarios := []struct {
		name          string
		port          string
		expectedError error
	}{
		{name: "empty port", port: "", expectedError: errEmptyPort},
		{name: "non-numeric port", port: "abc", expectedError: errPortNotAValidNumber},
		{name: "reserved port below 1024", port: "80", expectedError: errPortReserved},
		{name: "port beyond valid range", port: "70000", expectedError: errPortBeyondRange},
		{name: "lowest valid port", port: "1024", expectedError: nil},
		{name: "highest valid port", port: "65535", expectedError: nil},
		{name: "typical valid port", port: "8080", expectedError: nil},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			err := validatePort(scenario.port)
			if scenario.expectedError != nil {
				assert.ErrorIs(t, err, scenario.expectedError)
				return
			}
			assert.NoError(t, err)
		})
	}
}

// TestNewServer confirms NewServer surfaces validation failures and, on a valid
// port, returns a server with its address set and its channels initialized ready
// for Run to select on.
func TestNewServer(t *testing.T) {
	t.Run("invalid port is rejected", func(t *testing.T) {
		srv, err := NewServer("0")
		assert.ErrorIs(t, err, errPortReserved)
		assert.Nil(t, srv)
	})

	t.Run("valid port builds a configured server", func(t *testing.T) {
		srv, err := NewServer("8080")
		assert.NoError(t, err)
		assert.NotNil(t, srv)
		assert.Equal(t, ":8080", srv.restServer.Addr)
		assert.NotNil(t, srv.ServerError)
		assert.NotNil(t, srv.ShutDown)
	})
}
