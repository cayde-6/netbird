package routemanager

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/netbirdio/netbird/client/internal/peer"
	"github.com/netbirdio/netbird/client/internal/routeselector"
	"github.com/netbirdio/netbird/route"
	"github.com/netbirdio/netbird/shared/management/domain"
)

// A domain-based route is carried by a connected peer and must be reported as
// active. The status recorder keys peer routes by handler.String(), which is the
// domain list for dynamic routes, never the 192.0.2.0/32 placeholder that
// management stores in Network.
func TestGetActiveClientRoutesIncludesDomainRoutes(t *testing.T) {
	const peerKey = "peerA"

	recorder := peer.NewRecorder("https://mgm")
	require.NoError(t, recorder.AddPeer(peerKey, "vpn-me.netbird.cloud", "100.64.0.1", ""))
	require.NoError(t, recorder.UpdatePeerState(peer.State{
		PubKey:     peerKey,
		ConnStatus: peer.StatusConnected,
	}))

	dynamic := &route.Route{
		ID:          "r1",
		NetID:       "corp-domains",
		Peer:        peerKey,
		Network:     netip.MustParsePrefix("192.0.2.0/32"),
		Domains:     domain.List{"gitlab.example.com"},
		NetworkType: route.DomainNetwork,
		Enabled:     true,
	}
	require.NoError(t, recorder.AddPeerStateRoute(peerKey, dynamic.NetString(), route.ResID("res1")))

	mgr := &DefaultManager{
		clientRoutes:   route.HAMap{dynamic.GetHAUniqueID(): []*route.Route{dynamic}},
		statusRecorder: recorder,
		routeSelector:  routeselector.NewRouteSelector(),
	}

	require.Contains(t, mgr.GetActiveClientRoutes(), dynamic.GetHAUniqueID())
}
