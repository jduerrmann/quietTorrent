package vpnnet

import (
	"errors"
	"math/bits"
	"syscall"

	"golang.org/x/sys/windows"
)

// IP_UNICAST_IF and IPV6_UNICAST_IF from ws2ipdef.h.
const (
	ipUnicastIf   = 31
	ipv6UnicastIf = 31
)

// unicastIf forces a socket's outgoing interface, so a packet cannot take
// another route even if the routing table would send it elsewhere.
func unicastIf(index uint32, v6 bool) func(string, string, syscall.RawConn) error {
	return func(_, _ string, c syscall.RawConn) error {
		var serr error
		err := c.Control(func(fd uintptr) {
			if v6 {
				serr = windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IPV6, ipv6UnicastIf, int(index))
				return
			}
			// IPv4 wants the index in network byte order, IPv6 in host order.
			serr = windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, ipUnicastIf, int(bits.ReverseBytes32(index)))
		})
		return errors.Join(err, serr)
	}
}
