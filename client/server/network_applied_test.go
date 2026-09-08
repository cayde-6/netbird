package server

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/netbirdio/netbird/client/internal/peer"
	"github.com/netbirdio/netbird/route"
	"github.com/netbirdio/netbird/shared/management/domain"
)

func TestAppliedByNetIDReportsCarryingPeer(t *testing.T) {
	const peerKey = "peerA"

	recorder := peer.NewRecorder("https://mgm")
	require.NoError(t, recorder.AddPeer(peerKey, "vpn-me.netbird.cloud", "100.64.0.1", ""))
	require.NoError(t, recorder.UpdatePeerState(peer.State{
		PubKey:     peerKey,
		ConnStatus: peer.StatusConnected,
	}))

	r := &route.Route{
		ID:          "r1",
		NetID:       "corp-domains",
		Peer:        peerKey,
		Network:     netip.MustParsePrefix("192.0.2.0/32"),
		Domains:     domain.List{"gitlab.example.com"},
		NetworkType: route.DomainNetwork,
		Enabled:     true,
	}
	require.NoError(t, recorder.AddPeerStateRoute(peerKey, r.NetString(), r.GetResourceID()))

	got := appliedByNetID(route.HAMap{r.GetHAUniqueID(): []*route.Route{r}}, recorder)

	require.Equal(t, map[route.NetID]appliedNetwork{
		"corp-domains": {Peer: "vpn-me.netbird.cloud", Domains: domain.List{"gitlab.example.com"}},
	}, got)
}

// A route rewritten by the split tunnel (route/route.go's Network becomes a
// placeholder, the real destinations live in Domains) must report those
// rewritten domains, not the domains the server originally offered for the
// network — appliedByNetID reads them straight off the carrying route.
func TestAppliedByNetIDReportsRewrittenDomains(t *testing.T) {
	const peerKey = "peerA"

	recorder := peer.NewRecorder("https://mgm")
	require.NoError(t, recorder.AddPeer(peerKey, "vpn-me.netbird.cloud", "100.64.0.1", ""))
	require.NoError(t, recorder.UpdatePeerState(peer.State{
		PubKey:     peerKey,
		ConnStatus: peer.StatusConnected,
	}))

	// A split tunnel rewrite: NetID matches the exit node the server offered,
	// but Network/NetworkType/Domains describe the rewritten domain route.
	r := &route.Route{
		ID:          "r1",
		NetID:       "exit",
		Peer:        peerKey,
		Network:     netip.Prefix{},
		Domains:     domain.List{"corp.example.com", "wiki.example.com"},
		NetworkType: route.DomainNetwork,
		Enabled:     true,
	}
	require.NoError(t, recorder.AddPeerStateRoute(peerKey, r.NetString(), r.GetResourceID()))

	got := appliedByNetID(route.HAMap{r.GetHAUniqueID(): []*route.Route{r}}, recorder)

	require.Equal(t, map[route.NetID]appliedNetwork{
		"exit": {Peer: "vpn-me.netbird.cloud", Domains: domain.List{"corp.example.com", "wiki.example.com"}},
	}, got)
}

// TestAppliedByNetIDPrefersConnectedHAPeer covers an HA group where the first
// route in the slice belongs to a peer the recorder knows about but that is
// not actually carrying the route (disconnected, or connected but not yet
// carrying this specific route). appliedByNetID must report the peer that is
// really carrying the route, not just the first one the recorder recognizes.
func TestAppliedByNetIDPrefersConnectedHAPeer(t *testing.T) {
	const (
		disconnectedPeer = "peerA"
		carryingPeer     = "peerB"
	)

	recorder := peer.NewRecorder("https://mgm")
	require.NoError(t, recorder.AddPeer(disconnectedPeer, "standby.netbird.cloud", "100.64.0.1", ""))
	require.NoError(t, recorder.UpdatePeerState(peer.State{
		PubKey:     disconnectedPeer,
		ConnStatus: peer.StatusIdle,
	}))

	require.NoError(t, recorder.AddPeer(carryingPeer, "active.netbird.cloud", "100.64.0.2", ""))
	require.NoError(t, recorder.UpdatePeerState(peer.State{
		PubKey:     carryingPeer,
		ConnStatus: peer.StatusConnected,
	}))

	network := netip.MustParsePrefix("10.0.0.0/24")

	rDisconnected := &route.Route{
		ID:          "r1",
		NetID:       "ha-net",
		Peer:        disconnectedPeer,
		Network:     network,
		NetworkType: route.IPv4Network,
		Enabled:     true,
	}
	rCarrying := &route.Route{
		ID:          "r2",
		NetID:       "ha-net",
		Peer:        carryingPeer,
		Network:     network,
		NetworkType: route.IPv4Network,
		Enabled:     true,
	}
	require.Equal(t, rDisconnected.GetHAUniqueID(), rCarrying.GetHAUniqueID())
	require.NoError(t, recorder.AddPeerStateRoute(carryingPeer, rCarrying.NetString(), rCarrying.GetResourceID()))

	active := route.HAMap{rDisconnected.GetHAUniqueID(): []*route.Route{rDisconnected, rCarrying}}
	got := appliedByNetID(active, recorder)

	require.Equal(t, map[route.NetID]appliedNetwork{"ha-net": {Peer: "active.netbird.cloud"}}, got)
}

func TestAppliedByNetIDSkipsUnknownPeer(t *testing.T) {
	recorder := peer.NewRecorder("https://mgm")

	r := &route.Route{
		ID:          "r2",
		NetID:       "exit",
		Peer:        "ghost",
		Network:     netip.MustParsePrefix("0.0.0.0/0"),
		NetworkType: route.IPv4Network,
		Enabled:     true,
	}

	require.Empty(t, appliedByNetID(route.HAMap{r.GetHAUniqueID(): []*route.Route{r}}, recorder))
}
