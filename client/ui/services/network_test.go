//go:build !android && !ios && !freebsd && !js

package services

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/netbirdio/netbird/client/proto"
)

// TestNetworkFromPresence pins the presence contract networkFromProto exists
// for: an old daemon that predates the optional applied field leaves it nil,
// and that must surface as AppliedKnown=false (not as a false "not applied"),
// while a new daemon setting the field — including explicitly to false —
// must surface as known.
func TestNetworkFromPresence(t *testing.T) {
	tests := []struct {
		name             string
		applied          *bool
		wantApplied      bool
		wantAppliedKnown bool
	}{
		{
			name:             "field unset: an old daemon that predates applied",
			applied:          nil,
			wantApplied:      false,
			wantAppliedKnown: false,
		},
		{
			name:             "field explicitly true",
			applied:          boolPtr(true),
			wantApplied:      true,
			wantAppliedKnown: true,
		},
		{
			name:             "field explicitly false: a new daemon reporting not applied",
			applied:          boolPtr(false),
			wantApplied:      false,
			wantAppliedKnown: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := networkFromProto(&proto.Network{ID: "corp", Applied: tt.applied})
			require.Equal(t, tt.wantApplied, n.Applied)
			require.Equal(t, tt.wantAppliedKnown, n.AppliedKnown)
		})
	}
}

func boolPtr(b bool) *bool { return &b }
