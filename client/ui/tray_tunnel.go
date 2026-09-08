//go:build !android && !ios && !freebsd && !js

package main

import (
	"sort"
	"strconv"

	"github.com/netbirdio/netbird/client/ui/services"
)

type tunnelMode int

const (
	// tunnelModeNone: no network route is installed, all traffic goes out
	// through the local default gateway.
	tunnelModeNone tunnelMode = iota
	// tunnelModeSplit: some routes are installed, the default route is not.
	tunnelModeSplit
	// tunnelModeFull: a default route is installed, all traffic is tunnelled.
	tunnelModeFull
)

// tunnelState is what the tray shows about routing. It is derived from applied
// state only: a selected but uninstalled network changes nothing here.
type tunnelState struct {
	Mode       tunnelMode
	Peer       string
	Networks   int
	IPs        int
	ExitNodeID string
}

// tunnelStateFromNetworks reduces the network list to what the user needs to
// know: whether everything is tunnelled, only some destinations are, or nothing is.
func tunnelStateFromNetworks(networks []services.Network) tunnelState {
	st := tunnelState{Mode: tunnelModeNone}
	// splitPeer/splitPeerConsistent track whether every split-tunnel network
	// applied so far routes through the same peer: Peer can only name a single
	// peer, so it stays empty once that stops being true.
	splitPeer := ""
	splitPeerConsistent := true
	// ips counts distinct addresses across all applied networks: two domains
	// behind the same reverse proxy resolving to one address must count once,
	// not once per domain that resolved to it.
	ips := make(map[string]struct{})
	for _, n := range networks {
		if !n.Applied {
			continue
		}
		st.Networks++
		for _, addrs := range n.ResolvedIPs {
			for _, ip := range addrs {
				ips[ip] = struct{}{}
			}
		}
		// Range describes what the server offered, not what is actually
		// routed: a split tunnel rewrites a 0.0.0.0/0 offer into a route
		// scoped to specific domains, so a default-route Range with
		// non-empty Domains still carries only that traffic, not everything.
		if rangeIsDefaultRoute(n.Range) && len(n.Domains) == 0 {
			// A full tunnel is defined by its exit node, not by whichever
			// network happened to come first; the last one wins, same as ExitNodeID.
			st.Mode = tunnelModeFull
			st.ExitNodeID = n.ID
			st.Peer = n.RoutingPeer
			continue
		}
		if st.Mode == tunnelModeNone {
			st.Mode = tunnelModeSplit
		}
		if n.RoutingPeer == "" || (splitPeer != "" && splitPeer != n.RoutingPeer) {
			splitPeerConsistent = false
		} else if splitPeer == "" {
			splitPeer = n.RoutingPeer
		}
	}
	if st.Mode == tunnelModeSplit && splitPeerConsistent {
		st.Peer = splitPeer
	}
	st.IPs = len(ips)
	return st
}

// allAppliedKnown reports whether every network in the list carries presence
// for its applied field. A daemon that predates the optional applied field
// (client/proto/daemon.proto) leaves it unset for every network it reports;
// the compat probe in services/compat.go doesn't catch this case, since it
// only checks whether WailsUIReady exists. An empty list is vacuously known:
// there is nothing to check, so "no routes" is simply true.
func allAppliedKnown(networks []services.Network) bool {
	for _, n := range networks {
		if !n.AppliedKnown {
			return false
		}
	}
	return true
}

// tunnelRowLabel renders the tunnel state for the tray row. Split tunnelling
// with mixed routing peers (Peer left empty by tunnelStateFromNetworks) gets
// its own string rather than reusing tray.tunnel.split with an empty {peer}.
func (t *Tray) tunnelRowLabel(st tunnelState) string {
	switch st.Mode {
	case tunnelModeFull:
		return t.loc.T("tray.tunnel.full", "name", st.ExitNodeID)
	case tunnelModeSplit:
		if st.Peer == "" {
			return t.loc.T("tray.tunnel.splitNoPeer",
				"networks", strconv.Itoa(st.Networks),
				"ips", strconv.Itoa(st.IPs))
		}
		return t.loc.T("tray.tunnel.split",
			"networks", strconv.Itoa(st.Networks),
			"ips", strconv.Itoa(st.IPs),
			"peer", st.Peer)
	default:
		return t.loc.T("tray.tunnel.none")
	}
}

// tunnelChangeMessageKey returns the i18n key for a mode transition, or "" when
// nothing should be shown to the user. A same-mode transition is normally
// silent, except Full→Full with a different ExitNodeID: the exit node moved
// from A to B, so the last toast shown ("All traffic now goes through A")
// would otherwise sit there having become false.
func tunnelChangeMessageKey(prev, next tunnelState) string {
	if prev.Mode == next.Mode && !(next.Mode == tunnelModeFull && prev.ExitNodeID != next.ExitNodeID) {
		return ""
	}
	switch next.Mode {
	case tunnelModeFull:
		return "notify.tunnel.full"
	case tunnelModeSplit:
		return "notify.tunnel.split"
	default:
		return "notify.tunnel.lost"
	}
}

// notifyTunnelChange announces a mode transition. Sends are best-effort; the
// tray row remains the source of truth.
func (t *Tray) notifyTunnelChange(key string, st tunnelState) {
	t.notify(t.loc.T("notify.tunnel.title"), t.loc.T(key, "name", st.ExitNodeID), notifyIDTunnelMode)
}

// tunnelDomain is one tunnel-submenu row's data: a resolved domain and how
// many addresses it currently maps to. Kept as data, not a rendered string —
// a rendered cache wouldn't survive a language switch, since applyLanguage
// repaints the menu from the cache rather than re-fetching from the daemon.
type tunnelDomain struct {
	Domain string
	IPs    int
}

// tunnelDomainRows collects one row per resolved domain across applied
// networks. Rows key off ResolvedIPs rather than Domains: Domains holds the
// configured pattern (e.g. "*.example.com"), while ResolvedIPs is keyed by
// the domain that actually resolved (client/server/network.go:129-134) — on
// the DNS interceptor path that's the literal queried FQDN, trailing dot
// included. Sorted by Domain (not by the rendered row) so the submenu order
// doesn't depend on IP counts and doesn't reshuffle on every repaint — map
// iteration order is randomized. Never nil so callers can render an empty
// result directly.
func tunnelDomainRows(networks []services.Network) []tunnelDomain {
	rows := []tunnelDomain{}
	for _, n := range networks {
		if !n.Applied {
			continue
		}
		for domain, addrs := range n.ResolvedIPs {
			rows = append(rows, tunnelDomain{Domain: domain, IPs: len(addrs)})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Domain < rows[j].Domain })
	return rows
}

// fillTunnelSubmenu paints the precomputed tunnel-domain rows. Callers must
// hold menuMu: like fillExitNodeSubmenu/fillProfileSubmenu, it touches
// t.tunnelSubmenu and t.tunnelSubmenuItem, which relayoutMenu reassigns on
// every buildMenu call under that lock.
func (t *Tray) fillTunnelSubmenu(rows []tunnelDomain) {
	if t.tunnelSubmenu == nil {
		return
	}
	t.tunnelSubmenu.Clear()
	for _, row := range rows {
		label := t.loc.T("tray.tunnel.domainRow", "domain", row.Domain, "ips", strconv.Itoa(row.IPs))
		t.tunnelSubmenu.Add(label).SetEnabled(false)
	}
	if t.tunnelSubmenuItem != nil {
		t.tunnelSubmenuItem.SetEnabled(len(rows) > 0)
	}
}
