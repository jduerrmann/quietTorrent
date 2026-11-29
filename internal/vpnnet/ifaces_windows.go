package vpnnet

import (
	"errors"
	"net/netip"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Interfaces lists the adapters Windows knows, with the unicast addresses
// that are ready for use and each adapter's own DNS servers.
func Interfaces() ([]Interface, error) {
	size := uint32(16 << 10)
	for range 4 {
		buf := make([]byte, size)
		head := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC,
			windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST, 0, head, &size)
		if err == nil {
			return convert(head), nil
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			return nil, os.NewSyscallError("GetAdaptersAddresses", err)
		}
	}
	return nil, errors.New("vpnnet: adapter list keeps growing")
}

func convert(head *windows.IpAdapterAddresses) []Interface {
	var out []Interface
	for aa := head; aa != nil; aa = aa.Next {
		ifc := Interface{
			Index4:      aa.IfIndex,
			Index6:      aa.Ipv6IfIndex,
			Name:        windows.UTF16PtrToString(aa.FriendlyName),
			Description: windows.UTF16PtrToString(aa.Description),
			Up:          aa.OperStatus == windows.IfOperStatusUp,
		}
		for u := aa.FirstUnicastAddress; u != nil; u = u.Next {
			// Tentative, duplicate and deprecated addresses are not used for new sockets.
			if u.DadState != windows.IpDadStatePreferred {
				continue
			}
			if a, ok := netip.AddrFromSlice(u.Address.IP()); ok {
				ifc.Addrs = append(ifc.Addrs, a.Unmap())
			}
		}
		for d := aa.FirstDnsServerAddress; d != nil; d = d.Next {
			if a, ok := netip.AddrFromSlice(d.Address.IP()); ok {
				ifc.DNS = append(ifc.DNS, a.Unmap())
			}
		}
		out = append(out, ifc)
	}
	return out
}
