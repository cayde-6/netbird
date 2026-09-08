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

// When split tunneling is configured, GetActiveClientRoutes must return the
// routes the way they are actually applied to the system: the exit node's
// offered 0.0.0.0/0 rewritten into the configured domain route, not the raw
// exit node route the server offered. Callers (e.g. ListNetworks) rely on
// this to report the domains that are really being routed.
func TestGetActiveClientRoutesAppliesSplitTunnelRewrite(t *testing.T) {
	const peerKey = "peerA"

	spec, err := ParseSpec([]string{"example.com"})
	require.NoError(t, err)

	exit := &route.Route{
		NetID:   "exitA",
		Network: netip.MustParsePrefix("0.0.0.0/0"),
		Peer:    peerKey,
	}

	// Compute the expected rewritten route the same way selectedRoutes does,
	// so the test doesn't duplicate Transform's rewriting logic.
	rewritten := Transform(route.HAMap{exit.GetHAUniqueID(): {exit}}, spec)
	require.Len(t, rewritten, 1)
	var domainRoute *route.Route
	for _, routes := range rewritten {
		require.Len(t, routes, 1)
		domainRoute = routes[0]
	}
	require.Equal(t, route.DomainNetwork, domainRoute.NetworkType)

	recorder := peer.NewRecorder("https://mgm")
	require.NoError(t, recorder.AddPeer(peerKey, "vpn-me.netbird.cloud", "100.64.0.1", ""))
	require.NoError(t, recorder.UpdatePeerState(peer.State{
		PubKey:     peerKey,
		ConnStatus: peer.StatusConnected,
	}))
	require.NoError(t, recorder.AddPeerStateRoute(peerKey, domainRoute.NetString(), route.ResID("res1")))

	mgr := &DefaultManager{
		clientRoutes:   route.HAMap{exit.GetHAUniqueID(): {exit}},
		statusRecorder: recorder,
		routeSelector:  routeselector.NewRouteSelector(),
		splitTunnel:    spec,
	}

	active := mgr.GetActiveClientRoutes()
	got, ok := active[domainRoute.GetHAUniqueID()]
	require.True(t, ok, "active routes must contain the rewritten domain route")
	require.Len(t, got, 1)
	require.Equal(t, route.DomainNetwork, got[0].NetworkType)
	require.Equal(t, spec.Domains, got[0].Domains)
}
