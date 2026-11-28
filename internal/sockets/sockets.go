// Package sockets lists the TCP and UDP sockets Windows reports for one
// process, so tests can catch sockets that bypassed the VPN-bound dialer.
package sockets

import (
	"encoding/binary"
	"errors"
	"net/netip"
)

// Socket is one entry of the Windows TCP or UDP owner tables.
type Socket struct {
	Proto  string // "tcp4", "tcp6", "udp4" or "udp6"
	Local  netip.AddrPort
	Remote netip.AddrPort // zero for UDP
	State  uint32         // MIB_TCP_STATE for TCP, zero for UDP
	PID    uint32
}

var errShort = errors.New("sockets: table shorter than its entry count")

// Row sizes of MIB_TCPROW_OWNER_PID, MIB_TCP6ROW_OWNER_PID,
// MIB_UDPROW_OWNER_PID and MIB_UDP6ROW_OWNER_PID.
const (
	tcp4Row = 24
	tcp6Row = 56
	udp4Row = 12
	udp6Row = 28
)

// rows checks the entry count against the buffer and returns the row bytes.
func rows(b []byte, size int) ([][]byte, error) {
	if len(b) < 4 {
		return nil, errShort
	}
	n := uint64(binary.LittleEndian.Uint32(b))
	if n > uint64((len(b)-4)/size) {
		return nil, errShort
	}
	out := make([][]byte, n)
	for i := range out {
		off := 4 + i*size
		out[i] = b[off : off+size]
	}
	return out, nil
}

func dword(b []byte, off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }

// netPort reads a port stored in network byte order in the low word of a DWORD.
func netPort(b []byte, off int) uint16 { return binary.BigEndian.Uint16(b[off:]) }

func addr4(b []byte, off int) netip.Addr { return netip.AddrFrom4([4]byte(b[off : off+4])) }

func addr6(b []byte, off int) netip.Addr { return netip.AddrFrom16([16]byte(b[off : off+16])) }

func parseTCP4(b []byte) ([]Socket, error) {
	rs, err := rows(b, tcp4Row)
	out := make([]Socket, len(rs))
	for i, r := range rs {
		out[i] = Socket{
			Proto:  "tcp4",
			State:  dword(r, 0),
			Local:  netip.AddrPortFrom(addr4(r, 4), netPort(r, 8)),
			Remote: netip.AddrPortFrom(addr4(r, 12), netPort(r, 16)),
			PID:    dword(r, 20),
		}
	}
	return out, err
}

func parseTCP6(b []byte) ([]Socket, error) {
	rs, err := rows(b, tcp6Row)
	out := make([]Socket, len(rs))
	for i, r := range rs {
		out[i] = Socket{
			Proto:  "tcp6",
			Local:  netip.AddrPortFrom(addr6(r, 0), netPort(r, 20)),
			Remote: netip.AddrPortFrom(addr6(r, 24), netPort(r, 44)),
			State:  dword(r, 48),
			PID:    dword(r, 52),
		}
	}
	return out, err
}

func parseUDP4(b []byte) ([]Socket, error) {
	rs, err := rows(b, udp4Row)
	out := make([]Socket, len(rs))
	for i, r := range rs {
		out[i] = Socket{Proto: "udp4", Local: netip.AddrPortFrom(addr4(r, 0), netPort(r, 4)), PID: dword(r, 8)}
	}
	return out, err
}

func parseUDP6(b []byte) ([]Socket, error) {
	rs, err := rows(b, udp6Row)
	out := make([]Socket, len(rs))
	for i, r := range rs {
		out[i] = Socket{Proto: "udp6", Local: netip.AddrPortFrom(addr6(r, 0), netPort(r, 20)), PID: dword(r, 24)}
	}
	return out, err
}
