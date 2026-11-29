// Package vpnnet is the one place in quietTorrent that opens sockets and
// resolves names: every socket is bound to the VPN adapter, every lookup
// goes to the VPN's DNS server, and nothing works while the VPN is gone.
package vpnnet

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
)

// Interface is one network adapter as Windows reports it; tests build these
// by hand so the selection logic runs without a VPN.
type Interface struct {
	Index4, Index6    uint32 // interface index for IPv4 and IPv6
	Name, Description string // friendly name and driver description
	Up                bool
	Addrs             []netip.Addr // unicast addresses ready for use
	DNS               []netip.Addr // the adapter's own DNS servers
}

// Binding is what every socket is bound to while the VPN is up. A zero V4 or
// V6 means that family is off.
type Binding struct {
	Index4, Index6 uint32
	V4, V6         netip.Addr
	DNS            []netip.Addr
}

var (
	ErrNotFound  = errors.New("vpnnet: no usable VPN adapter")
	ErrAmbiguous = errors.New("vpnnet: more than one usable VPN adapter")
)

// IsProton recognises the adapters of the Proton VPN app by name. The names
// ("ProtonVPN", "ProtonVPN TUN", "TAP-ProtonVPN Windows Adapter V9") are
// model knowledge and unverified until package 08 (Q-003).
func IsProton(ifc Interface) bool {
	return strings.Contains(strings.ToLower(ifc.Name), "protonvpn") ||
		strings.Contains(strings.ToLower(ifc.Description), "protonvpn")
}

// Pick returns the binding of the one usable adapter that match accepts.
// None or several is an error: the choice is never guessed.
func Pick(ifs []Interface, match func(Interface) bool) (Binding, error) {
	if match == nil {
		return Binding{}, ErrNotFound
	}
	var found []Binding
	for _, ifc := range ifs {
		if !ifc.Up || !match(ifc) {
			continue
		}
		if b, ok := bind(ifc); ok {
			found = append(found, b)
		}
	}
	switch len(found) {
	case 0:
		return Binding{}, ErrNotFound
	case 1:
		return found[0], nil
	default:
		return Binding{}, ErrAmbiguous
	}
}

// bind takes the first routable address of each family; IPv6 is on only when
// the adapter itself has one, so IPv6 never leaves outside the tunnel. Index
// 0 means the family is off on the adapter, and as IP_UNICAST_IF it would
// mean "any interface", so that family stays off.
func bind(ifc Interface) (Binding, bool) {
	b := Binding{Index4: ifc.Index4, Index6: ifc.Index6}
	for _, a := range ifc.Addrs {
		a = a.Unmap()
		switch {
		case !routable(a):
		case a.Is4() && !b.V4.IsValid() && ifc.Index4 != 0:
			b.V4 = a
		case a.Is6() && !b.V6.IsValid() && ifc.Index6 != 0:
			b.V6 = a
		}
	}
	if !b.V4.IsValid() && !b.V6.IsValid() {
		return Binding{}, false
	}
	for _, d := range ifc.DNS {
		d = d.Unmap()
		if routable(d) && (d.Is4() && b.V4.IsValid() || d.Is6() && b.V6.IsValid()) {
			b.DNS = append(b.DNS, d)
		}
	}
	return b, true
}

// siteLocal is deprecated (RFC 3879); Windows fills it in as placeholder DNS.
var siteLocal = netip.MustParsePrefix("fec0::/10")

// routable excludes loopback, link-local, multicast and unspecified addresses;
// private IPv4 and unique local IPv6 count, since they sit inside the tunnel.
func routable(a netip.Addr) bool {
	return a.IsGlobalUnicast() && !siteLocal.Contains(a)
}

// Equal reports whether two bindings put sockets on the same place.
func (b Binding) Equal(o Binding) bool {
	return b.Index4 == o.Index4 && b.Index6 == o.Index6 &&
		b.V4 == o.V4 && b.V6 == o.V6 && slices.Equal(b.DNS, o.DNS)
}
