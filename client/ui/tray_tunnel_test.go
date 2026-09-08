//go:build !android && !ios && !freebsd && !js

package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/netbirdio/netbird/client/ui/services"
)

func TestTunnelStateFromNetworks(t *testing.T) {
	tests := []struct {
		name     string
		networks []services.Network
		want     tunnelState
	}{
		{
			name:     "no networks at all",
			networks: nil,
			want:     tunnelState{Mode: tunnelModeNone},
		},
		{
			// The exact state observed on the reporter's machine: an exit node
			// is selected but never installed, so traffic is not tunnelled.
			name: "exit node selected but not applied",
			networks: []services.Network{
				{ID: "Exit Node ME", Range: "0.0.0.0/0", Selected: true, Applied: false},
			},
			want: tunnelState{Mode: tunnelModeNone},
		},
		{
			name: "applied exit node means full tunnel",
			networks: []services.Network{
				{ID: "Exit Node ME", Range: "0.0.0.0/0", Selected: true, Applied: true, RoutingPeer: "vpn-me"},
			},
			want: tunnelState{Mode: tunnelModeFull, Peer: "vpn-me", ExitNodeID: "Exit Node ME", Networks: 1},
		},
		{
			name: "applied domain network means split tunnel",
			networks: []services.Network{
				{
					ID:          "corp",
					Range:       "192.0.2.0/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-me",
					Domains:     []string{"gitlab.example.com", "wiki.example.com"},
					ResolvedIPs: map[string][]string{
						"gitlab.example.com": {"10.0.0.1", "10.0.0.2"},
						"wiki.example.com":   {"10.0.0.3"},
					},
				},
			},
			want: tunnelState{Mode: tunnelModeSplit, Peer: "vpn-me", Networks: 1, IPs: 3},
		},
		{
			// Order must not matter: a full tunnel wins regardless of where the
			// exit node falls in the list, and Peer names the exit node's peer,
			// not whichever network happened to come first.
			name: "full tunnel peer is the exit node's peer, domain network first",
			networks: []services.Network{
				{
					ID:          "corp",
					Range:       "192.0.2.0/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-eu",
					Domains:     []string{"gitlab.example.com"},
					ResolvedIPs: map[string][]string{
						"gitlab.example.com": {"10.0.0.1", "10.0.0.2"},
					},
				},
				{ID: "Exit Node ME", Range: "0.0.0.0/0", Selected: true, Applied: true, RoutingPeer: "vpn-me"},
			},
			want: tunnelState{Mode: tunnelModeFull, Peer: "vpn-me", ExitNodeID: "Exit Node ME", Networks: 2, IPs: 2},
		},
		{
			name: "full tunnel peer is the exit node's peer, exit node first",
			networks: []services.Network{
				{ID: "Exit Node ME", Range: "0.0.0.0/0", Selected: true, Applied: true, RoutingPeer: "vpn-me"},
				{
					ID:          "corp",
					Range:       "192.0.2.0/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-eu",
					Domains:     []string{"gitlab.example.com"},
					ResolvedIPs: map[string][]string{
						"gitlab.example.com": {"10.0.0.1", "10.0.0.2"},
					},
				},
			},
			want: tunnelState{Mode: tunnelModeFull, Peer: "vpn-me", ExitNodeID: "Exit Node ME", Networks: 2, IPs: 2},
		},
		{
			// Two split-tunnel networks routed through different peers: no
			// single peer describes the routing, so Peer stays empty.
			name: "split tunnel with different routing peers leaves peer empty",
			networks: []services.Network{
				{
					ID:          "corp",
					Range:       "192.0.2.0/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-eu",
					Domains:     []string{"gitlab.example.com"},
					ResolvedIPs: map[string][]string{
						"gitlab.example.com": {"10.0.0.1", "10.0.0.2"},
					},
				},
				{
					ID:          "dev",
					Range:       "192.0.2.128/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-us",
					Domains:     []string{"internal.example.com"},
					ResolvedIPs: map[string][]string{
						"internal.example.com": {"10.0.1.1"},
					},
				},
			},
			want: tunnelState{Mode: tunnelModeSplit, Networks: 2, IPs: 3},
		},
		{
			// Same routing peer on every applied split-tunnel network: Peer can
			// be named unambiguously.
			name: "split tunnel with matching routing peers fills peer",
			networks: []services.Network{
				{
					ID:          "corp",
					Range:       "192.0.2.0/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-eu",
					Domains:     []string{"gitlab.example.com"},
					ResolvedIPs: map[string][]string{
						"gitlab.example.com": {"10.0.0.1", "10.0.0.2"},
					},
				},
				{
					ID:          "dev",
					Range:       "192.0.2.128/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-eu",
					Domains:     []string{"internal.example.com"},
					ResolvedIPs: map[string][]string{
						"internal.example.com": {"10.0.1.1"},
					},
				},
			},
			want: tunnelState{Mode: tunnelModeSplit, Peer: "vpn-eu", Networks: 2, IPs: 3},
		},
		{
			// A selected-but-unapplied network alongside an applied one must not
			// pollute the counters or the peer.
			name: "unapplied network does not affect counters",
			networks: []services.Network{
				{
					ID:          "corp",
					Range:       "192.0.2.0/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-eu",
					Domains:     []string{"gitlab.example.com"},
					ResolvedIPs: map[string][]string{
						"gitlab.example.com": {"10.0.0.1", "10.0.0.2"},
					},
				},
				{ID: "dev", Range: "192.0.2.128/32", Selected: true, Applied: false, RoutingPeer: "vpn-us"},
			},
			want: tunnelState{Mode: tunnelModeSplit, Peer: "vpn-eu", Networks: 1, IPs: 2},
		},
		{
			// gitlab.example.com and wiki.example.com sit behind the same
			// reverse proxy and resolve to the same address: it must be
			// counted once, not once per domain that resolved to it.
			name: "duplicate resolved ip across domains is counted once",
			networks: []services.Network{
				{
					ID:          "corp",
					Range:       "192.0.2.0/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-eu",
					Domains:     []string{"gitlab.example.com", "wiki.example.com"},
					ResolvedIPs: map[string][]string{
						"gitlab.example.com": {"10.0.0.1"},
						"wiki.example.com":   {"10.0.0.1"},
					},
				},
			},
			want: tunnelState{Mode: tunnelModeSplit, Peer: "vpn-eu", Networks: 1, IPs: 1},
		},
		{
			// The daemon comma-joins a v4+v6 exit node into one Range string
			// (client/server/network.go:99-102); rangeIsDefaultRoute parses
			// each part rather than string-comparing precisely for this.
			name: "comma-joined v4+v6 default route is still a full tunnel",
			networks: []services.Network{
				{ID: "Exit Node ME", Range: "0.0.0.0/0, ::/0", Selected: true, Applied: true, RoutingPeer: "vpn-me"},
			},
			want: tunnelState{Mode: tunnelModeFull, Peer: "vpn-me", ExitNodeID: "Exit Node ME", Networks: 1},
		},
		{
			// A default-route Range only describes what the server offered as
			// an exit node; a split tunnel rewrites that offer into routes
			// scoped to specific domains, so a network with non-empty Domains
			// is not carrying all traffic even though its Range is 0.0.0.0/0.
			name: "default range with domains is split, not full",
			networks: []services.Network{
				{
					ID:          "Exit Node ME",
					Range:       "0.0.0.0/0",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-me",
					Domains:     []string{"gitlab.example.com"},
					ResolvedIPs: map[string][]string{
						"gitlab.example.com": {"10.0.0.1", "10.0.0.2"},
					},
				},
			},
			want: tunnelState{Mode: tunnelModeSplit, Peer: "vpn-me", Networks: 1, IPs: 2},
		},
		{
			// "all peers match" must not degenerate into "first non-empty peer
			// matches": a later empty RoutingPeer has to break consistency too.
			name: "split tunnel peer consistency: first peer set, second empty",
			networks: []services.Network{
				{
					ID:          "corp",
					Range:       "192.0.2.0/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "vpn-eu",
					Domains:     []string{"gitlab.example.com"},
					ResolvedIPs: map[string][]string{
						"gitlab.example.com": {"10.0.0.1"},
					},
				},
				{
					ID:          "dev",
					Range:       "192.0.2.128/32",
					Selected:    true,
					Applied:     true,
					RoutingPeer: "",
					Domains:     []string{"internal.example.com"},
					ResolvedIPs: map[string][]string{
						"internal.example.com": {"10.0.1.1"},
					},
				},
			},
			want: tunnelState{Mode: tunnelModeSplit, Networks: 2, IPs: 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tunnelStateFromNetworks(tt.networks))
		})
	}
}

func TestTunnelDomainRows(t *testing.T) {
	tests := []struct {
		name     string
		networks []services.Network
		want     []tunnelDomain
	}{
		{
			name:     "no networks at all",
			networks: nil,
			want:     []tunnelDomain{},
		},
		{
			// Rows must key off ResolvedIPs, not Domains: Domains holds the
			// configured pattern ("*.example.com"), while ResolvedIPs is keyed
			// by the resolved domain the interceptor actually saw
			// (client/server/network.go:129-134), here "api.example.com."
			// with the trailing dot DNS resolution leaves in place.
			name: "row key comes from ResolvedIPs, not Domains",
			networks: []services.Network{
				{
					ID:      "corp",
					Applied: true,
					Domains: []string{"*.example.com"},
					ResolvedIPs: map[string][]string{
						"api.example.com.": {"10.0.0.1", "10.0.0.2"},
					},
				},
			},
			want: []tunnelDomain{{Domain: "api.example.com.", IPs: 2}},
		},
		{
			// Sorted by the Domain field itself, not by a rendered string —
			// a rendered-string sort would let the IP count skew the order
			// once formatting is involved. Networks and map keys are given
			// in reverse order on purpose.
			name: "result is sorted by domain regardless of map/network order",
			networks: []services.Network{
				{
					ID:      "corp",
					Applied: true,
					ResolvedIPs: map[string][]string{
						"zeta.example.com": {"10.0.0.1"},
					},
				},
				{
					ID:      "dev",
					Applied: true,
					ResolvedIPs: map[string][]string{
						"alpha.example.com": {"10.0.0.2", "10.0.0.3", "10.0.0.4", "10.0.0.5", "10.0.0.6", "10.0.0.7", "10.0.0.8", "10.0.0.9", "10.0.0.10", "10.0.0.11"},
					},
				},
			},
			want: []tunnelDomain{
				{Domain: "alpha.example.com", IPs: 10},
				{Domain: "zeta.example.com", IPs: 1},
			},
		},
		{
			name: "unapplied network is ignored",
			networks: []services.Network{
				{
					ID:      "corp",
					Applied: false,
					ResolvedIPs: map[string][]string{
						"gitlab.example.com": {"10.0.0.1"},
					},
				},
			},
			want: []tunnelDomain{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tunnelDomainRows(tt.networks))
		})
	}
}

func TestTunnelRowLabel(t *testing.T) {
	// NewLocalizer(nil, nil) is the documented test mode (localizer.go:31-32):
	// with no bundle wired, T returns the key unchanged, so the assertions
	// below pin which key tunnelRowLabel picks for each state.
	tr := &Tray{loc: NewLocalizer(nil, nil)}

	tests := []struct {
		name string
		st   tunnelState
		want string
	}{
		{
			name: "full tunnel",
			st:   tunnelState{Mode: tunnelModeFull, ExitNodeID: "Exit Node ME"},
			want: "tray.tunnel.full",
		},
		{
			name: "split tunnel with a single routing peer",
			st:   tunnelState{Mode: tunnelModeSplit, Peer: "vpn-eu", Networks: 2, IPs: 3},
			want: "tray.tunnel.split",
		},
		{
			// The case splitNoPeer exists for: mixed routing peers leave
			// tunnelStateFromNetworks' Peer empty, so tray.tunnel.split's
			// {peer} placeholder must not be used with nothing to fill it.
			name: "split tunnel with no single routing peer",
			st:   tunnelState{Mode: tunnelModeSplit, Networks: 2, IPs: 3},
			want: "tray.tunnel.splitNoPeer",
		},
		{
			name: "no tunnel",
			st:   tunnelState{Mode: tunnelModeNone},
			want: "tray.tunnel.none",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tr.tunnelRowLabel(tt.st))
		})
	}
}

func TestTunnelChangeMessage(t *testing.T) {
	full := tunnelState{Mode: tunnelModeFull, ExitNodeID: "Exit Node ME", Peer: "vpn-me", Networks: 1}
	fullOtherExitNode := tunnelState{Mode: tunnelModeFull, ExitNodeID: "Exit Node EU", Peer: "vpn-eu", Networks: 1}
	split := tunnelState{Mode: tunnelModeSplit, Peer: "vpn-me", Networks: 1, IPs: 3}
	none := tunnelState{Mode: tunnelModeNone}

	require.Empty(t, tunnelChangeMessageKey(split, split), "same mode must not notify")
	require.Equal(t, "notify.tunnel.full", tunnelChangeMessageKey(split, full))
	require.Equal(t, "notify.tunnel.split", tunnelChangeMessageKey(full, split))
	require.Equal(t, "notify.tunnel.lost", tunnelChangeMessageKey(split, none))
	require.Empty(t, tunnelChangeMessageKey(none, none))
	require.Equal(t, "notify.tunnel.full", tunnelChangeMessageKey(none, full))
	require.Equal(t, "notify.tunnel.split", tunnelChangeMessageKey(none, split))
	require.Equal(t, "notify.tunnel.lost", tunnelChangeMessageKey(full, none))
	require.Empty(t, tunnelChangeMessageKey(full, full), "full tunnel via the same exit node must not notify")
	require.Equal(t, "notify.tunnel.full", tunnelChangeMessageKey(full, fullOtherExitNode), "exit node moved while staying full tunnel")
}

func TestAllAppliedKnown(t *testing.T) {
	tests := []struct {
		name     string
		networks []services.Network
		want     bool
	}{
		{
			// Nothing to be unsure about, so the empty list is vacuously known —
			// "no routes" is simply true, not an artefact of an old daemon.
			name:     "empty list is known",
			networks: nil,
			want:     true,
		},
		{
			name: "every network carries applied presence",
			networks: []services.Network{
				{ID: "corp", AppliedKnown: true, Applied: true},
				{ID: "dev", AppliedKnown: true, Applied: false},
			},
			want: true,
		},
		{
			// A single old-daemon network is enough to make the whole snapshot
			// unknown: partial presence isn't trustworthy either.
			name: "one network missing presence makes the snapshot unknown",
			networks: []services.Network{
				{ID: "corp", AppliedKnown: true, Applied: true},
				{ID: "dev", AppliedKnown: false, Applied: false},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, allAppliedKnown(tt.networks))
		})
	}
}
