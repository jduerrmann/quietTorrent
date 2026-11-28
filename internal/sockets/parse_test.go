package sockets

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"testing"
)

// Layouts follow the iphlpapi structs MIB_TCPTABLE_OWNER_PID and friends:
// a DWORD entry count, then fixed-size rows of little-endian DWORDs, with
// addresses and ports in network byte order.

func le(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

// port encodes a port the way Windows stores it: network order in the low word.
func port(p uint16) []byte { return []byte{byte(p >> 8), byte(p), 0, 0} }

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func TestParseTCP4ReadsAddressesPortsStateAndPID(t *testing.T) {
	b := cat(le(1),
		le(5), // MIB_TCP_STATE_ESTAB
		[]byte{127, 0, 0, 1}, port(51413),
		[]byte{10, 2, 0, 1}, port(6881),
		le(4242))
	got, err := parseTCP4(b)
	if err != nil {
		t.Fatal(err)
	}
	want := Socket{
		Proto:  "tcp4",
		Local:  netip.MustParseAddrPort("127.0.0.1:51413"),
		Remote: netip.MustParseAddrPort("10.2.0.1:6881"),
		State:  5,
		PID:    4242,
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want [%+v]", got, want)
	}
}

func TestParseTCP6ReadsAddressesPortsStateAndPID(t *testing.T) {
	local := netip.MustParseAddr("::1").As16()
	remote := netip.MustParseAddr("2001:db8::7").As16()
	b := cat(le(1),
		local[:], le(0), port(443),
		remote[:], le(0), port(8080),
		le(2), // MIB_TCP_STATE_LISTEN
		le(77))
	got, err := parseTCP6(b)
	if err != nil {
		t.Fatal(err)
	}
	want := Socket{
		Proto:  "tcp6",
		Local:  netip.MustParseAddrPort("[::1]:443"),
		Remote: netip.MustParseAddrPort("[2001:db8::7]:8080"),
		State:  2,
		PID:    77,
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want [%+v]", got, want)
	}
}

func TestParseUDP4ReadsTwoRows(t *testing.T) {
	b := cat(le(2),
		[]byte{0, 0, 0, 0}, port(53), le(9),
		[]byte{192, 168, 1, 5}, port(6771), le(10))
	got, err := parseUDP4(b)
	if err != nil {
		t.Fatal(err)
	}
	want := []Socket{
		{Proto: "udp4", Local: netip.MustParseAddrPort("0.0.0.0:53"), PID: 9},
		{Proto: "udp4", Local: netip.MustParseAddrPort("192.168.1.5:6771"), PID: 10},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseUDP6ReadsAddressPortAndPID(t *testing.T) {
	local := netip.MustParseAddr("fe80::1").As16()
	b := cat(le(1), local[:], le(3), port(5353), le(11))
	got, err := parseUDP6(b)
	if err != nil {
		t.Fatal(err)
	}
	want := Socket{Proto: "udp6", Local: netip.MustParseAddrPort("[fe80::1]:5353"), PID: 11}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want [%+v]", got, want)
	}
}

func TestParseRejectsTablesShorterThanTheirCount(t *testing.T) {
	cases := map[string]func([]byte) ([]Socket, error){
		"tcp4": parseTCP4, "tcp6": parseTCP6, "udp4": parseUDP4, "udp6": parseUDP6,
	}
	for name, parse := range cases {
		for _, b := range [][]byte{nil, {1, 0}, cat(le(1), make([]byte, 8))} {
			if _, err := parse(b); !errors.Is(err, errShort) {
				t.Errorf("%s(%d bytes): err = %v, want errShort", name, len(b), err)
			}
		}
	}
}

func TestParseEmptyTableReturnsNoSockets(t *testing.T) {
	got, err := parseTCP4(le(0))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want no sockets and no error", got, err)
	}
}
