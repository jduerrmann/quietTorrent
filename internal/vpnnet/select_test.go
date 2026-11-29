package vpnnet

import (
	"errors"
	"net/netip"
	"slices"
	"testing"
)

// Adapter names below follow what the Proton VPN app is believed to create
// on Windows (model knowledge, unverified until package 08, Q-003).
func wireguard() Interface {
	return Interface{
		Index4: 17, Index6: 17,
		Name: "ProtonVPN", Description: "ProtonVPN Tunnel",
		Up:    true,
		Addrs: addrs("10.2.0.2"),
		DNS:   addrs("10.2.0.1"),
	}
}

func ethernet() Interface {
	return Interface{
		Index4: 5, Index6: 5,
		Name: "Ethernet", Description: "Intel(R) Ethernet Connection",
		Up:    true,
		Addrs: addrs("192.168.1.20", "fe80::1", "2001:db8:1::20"),
		DNS:   addrs("192.168.1.1"),
	}
}

func addrs(ss ...string) []netip.Addr {
	out := make([]netip.Addr, len(ss))
	for i, s := range ss {
		out[i] = netip.MustParseAddr(s)
	}
	return out
}

func TestIsProtonMatchesNameOrDescriptionIgnoringCase(t *testing.T) {
	for _, ifc := range []Interface{
		{Name: "ProtonVPN"},
		{Name: "ProtonVPN TUN"},
		{Name: "Ethernet 3", Description: "TAP-ProtonVPN Windows Adapter V9"},
		{Name: "protonvpn"},
	} {
		if !IsProton(ifc) {
			t.Errorf("IsProton(%q, %q) = false, want true", ifc.Name, ifc.Description)
		}
	}
	for _, ifc := range []Interface{ethernet(), {Name: "WireGuard", Description: "WireGuard Tunnel"}, {Name: "Proton"}} {
		if IsProton(ifc) {
			t.Errorf("IsProton(%q, %q) = true, want false", ifc.Name, ifc.Description)
		}
	}
}

func TestPickReturnsTheMatchingAdapterWithItsAddressAndDNS(t *testing.T) {
	b, err := Pick([]Interface{ethernet(), wireguard()}, IsProton)
	if err != nil {
		t.Fatal(err)
	}
	want := Binding{Index4: 17, Index6: 17, V4: netip.MustParseAddr("10.2.0.2"), DNS: addrs("10.2.0.1")}
	if !b.Equal(want) {
		t.Fatalf("Pick = %+v, want %+v", b, want)
	}
	if b.V6.IsValid() {
		t.Errorf("IPv6 on without an IPv6 address on the adapter: %v", b.V6)
	}
}

func TestPickWithoutAMatchingAdapterIsNotFound(t *testing.T) {
	if _, err := Pick([]Interface{ethernet()}, IsProton); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if _, err := Pick(nil, IsProton); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty list: err = %v, want ErrNotFound", err)
	}
}

func TestPickWithoutAMatcherIsNotFound(t *testing.T) {
	if _, err := Pick([]Interface{wireguard()}, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestPickIgnoresAnAdapterThatIsDown(t *testing.T) {
	w := wireguard()
	w.Up = false
	if _, err := Pick([]Interface{w}, IsProton); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestPickIgnoresAnAdapterWithOnlyLinkLocalAddresses(t *testing.T) {
	w := wireguard()
	w.Addrs = addrs("169.254.10.2", "fe80::2")
	if _, err := Pick([]Interface{w}, IsProton); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestPickRefusesTwoUsableMatchingAdapters(t *testing.T) {
	tap := wireguard()
	tap.Index4, tap.Index6, tap.Name = 23, 23, "ProtonVPN TUN"
	tap.Addrs = addrs("10.96.0.5")
	if _, err := Pick([]Interface{wireguard(), tap}, IsProton); !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("err = %v, want ErrAmbiguous", err)
	}
}

func TestPickSkipsAMatchingAdapterThatIsNotUsable(t *testing.T) {
	idle := wireguard()
	idle.Index4, idle.Name, idle.Up = 23, "ProtonVPN TUN", false
	b, err := Pick([]Interface{idle, wireguard()}, IsProton)
	if err != nil || b.Index4 != 17 {
		t.Fatalf("Pick = %+v, %v; want the usable adapter 17", b, err)
	}
}

func TestPickTurnsIPv6OnOnlyForARoutableAdapterAddress(t *testing.T) {
	for _, tc := range []struct {
		name string
		addr string
		on   bool
	}{
		{"global", "2001:db8:2::2", true},
		{"unique local", "fd00:abcd::2", true},
		{"link-local", "fe80::2", false},
		{"site-local placeholder", "fec0::2", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := wireguard()
			w.Addrs = append(w.Addrs, netip.MustParseAddr(tc.addr))
			b, err := Pick([]Interface{w}, IsProton)
			if err != nil {
				t.Fatal(err)
			}
			if b.V6.IsValid() != tc.on {
				t.Fatalf("V6 = %v, want on=%v", b.V6, tc.on)
			}
		})
	}
}

func TestPickAcceptsAnIPv6OnlyAdapter(t *testing.T) {
	w := wireguard()
	w.Addrs = addrs("2001:db8:2::2")
	w.DNS = addrs("2001:db8:2::1")
	b, err := Pick([]Interface{w}, IsProton)
	if err != nil {
		t.Fatal(err)
	}
	if b.V4.IsValid() || b.V6 != netip.MustParseAddr("2001:db8:2::2") {
		t.Fatalf("Pick = %+v, want IPv6 only", b)
	}
}

func TestPickKeepsOnlyDNSServersReachableThroughTheTunnel(t *testing.T) {
	w := wireguard()
	// Windows lists fec0:0:0:ffff::1-3 on adapters without IPv6 DNS; loopback
	// and link-local servers cannot be reached from a socket bound to the tunnel.
	w.DNS = addrs("10.2.0.1", "127.0.0.1", "169.254.1.1", "fec0:0:0:ffff::1", "fe80::1", "2001:db8:2::1", "::", "0.0.0.0", "224.0.0.251")
	b, err := Pick([]Interface{w}, IsProton)
	if err != nil {
		t.Fatal(err)
	}
	if want := addrs("10.2.0.1"); !slices.Equal(b.DNS, want) {
		t.Fatalf("DNS = %v, want %v (IPv6 server dropped while IPv6 is off)", b.DNS, want)
	}

	w.Addrs = append(w.Addrs, netip.MustParseAddr("2001:db8:2::2"))
	b, err = Pick([]Interface{w}, IsProton)
	if err != nil {
		t.Fatal(err)
	}
	if want := addrs("10.2.0.1", "2001:db8:2::1"); !slices.Equal(b.DNS, want) {
		t.Fatalf("DNS = %v, want %v", b.DNS, want)
	}
}

func TestPickWithoutDNSStillBindsButHasNoServer(t *testing.T) {
	w := wireguard()
	w.DNS = nil
	b, err := Pick([]Interface{w}, IsProton)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.DNS) != 0 || !b.V4.IsValid() {
		t.Fatalf("Pick = %+v, want an address and no DNS", b)
	}
}

func TestPickUsesTheFirstUsableAddressOfEachFamily(t *testing.T) {
	w := wireguard()
	w.Addrs = addrs("169.254.0.9", "10.2.0.2", "10.2.0.3", "fe80::9", "2001:db8:2::2", "2001:db8:2::3")
	b, err := Pick([]Interface{w}, IsProton)
	if err != nil {
		t.Fatal(err)
	}
	if b.V4 != netip.MustParseAddr("10.2.0.2") || b.V6 != netip.MustParseAddr("2001:db8:2::2") {
		t.Fatalf("Pick = %+v", b)
	}
}

func TestPickTurnsAFamilyOffWhenItsInterfaceIndexIsZero(t *testing.T) {
	w := wireguard()
	w.Addrs = addrs("10.2.0.2", "2001:db8:2::2")
	w.Index6 = 0
	b, err := Pick([]Interface{w}, IsProton)
	if err != nil {
		t.Fatal(err)
	}
	if !b.V4.IsValid() || b.V6.IsValid() {
		t.Fatalf("Pick = %+v, want IPv4 only", b)
	}
	w.Index4 = 0
	if _, err := Pick([]Interface{w}, IsProton); !errors.Is(err, ErrNotFound) {
		t.Fatalf("both indexes zero: err = %v, want ErrNotFound", err)
	}
}

func TestPickUnmapsIPv4MappedAddresses(t *testing.T) {
	w := wireguard()
	w.Addrs = addrs("::ffff:10.2.0.2")
	w.DNS = addrs("::ffff:10.2.0.1")
	b, err := Pick([]Interface{w}, IsProton)
	if err != nil {
		t.Fatal(err)
	}
	if b.V4 != netip.MustParseAddr("10.2.0.2") || b.V6.IsValid() || !slices.Equal(b.DNS, addrs("10.2.0.1")) {
		t.Fatalf("Pick = %+v", b)
	}
}

func TestBindingEqualComparesEveryField(t *testing.T) {
	a := Binding{Index4: 1, Index6: 1, V4: netip.MustParseAddr("10.2.0.2"), DNS: addrs("10.2.0.1")}
	for name, b := range map[string]Binding{
		"index4": {Index4: 2, Index6: 1, V4: a.V4, DNS: a.DNS},
		"index6": {Index4: 1, Index6: 2, V4: a.V4, DNS: a.DNS},
		"v4":     {Index4: 1, Index6: 1, V4: netip.MustParseAddr("10.2.0.3"), DNS: a.DNS},
		"v6":     {Index4: 1, Index6: 1, V4: a.V4, V6: netip.MustParseAddr("2001:db8::1"), DNS: a.DNS},
		"dns":    {Index4: 1, Index6: 1, V4: a.V4, DNS: addrs("10.2.0.9")},
	} {
		if a.Equal(b) {
			t.Errorf("%s: Equal = true for different bindings", name)
		}
	}
	if !a.Equal(Binding{Index4: 1, Index6: 1, V4: a.V4, DNS: addrs("10.2.0.1")}) {
		t.Error("Equal = false for equal bindings")
	}
}
