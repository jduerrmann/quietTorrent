package sockets

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi    = windows.NewLazySystemDLL("iphlpapi.dll")
	extendedTCP = iphlpapi.NewProc("GetExtendedTcpTable")
	extendedUDP = iphlpapi.NewProc("GetExtendedUdpTable")
)

// Table classes from TCP_TABLE_CLASS and UDP_TABLE_CLASS.
const (
	tcpTableOwnerPIDAll = 5
	udpTableOwnerPID    = 1
)

// ForProcess returns every TCP and UDP socket, IPv4 and IPv6, that Windows
// reports for the process pid.
func ForProcess(pid uint32) ([]Socket, error) {
	tables := []struct {
		proc   *windows.LazyProc
		family uint32
		class  uint32
		parse  func([]byte) ([]Socket, error)
	}{
		{extendedTCP, windows.AF_INET, tcpTableOwnerPIDAll, parseTCP4},
		{extendedTCP, windows.AF_INET6, tcpTableOwnerPIDAll, parseTCP6},
		{extendedUDP, windows.AF_INET, udpTableOwnerPID, parseUDP4},
		{extendedUDP, windows.AF_INET6, udpTableOwnerPID, parseUDP6},
	}
	var out []Socket
	for _, t := range tables {
		b, err := fetch(t.proc, t.family, t.class)
		if err != nil {
			return nil, err
		}
		ss, err := t.parse(b)
		if err != nil {
			return nil, err
		}
		for _, s := range ss {
			if s.PID == pid {
				out = append(out, s)
			}
		}
	}
	return out, nil
}

// fetch calls an iphlpapi table function, growing the buffer while the
// table grows between the size query and the read.
func fetch(proc *windows.LazyProc, family, class uint32) ([]byte, error) {
	size := uint32(4096)
	for range 8 {
		b := make([]byte, size)
		r, _, _ := proc.Call(
			uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)),
			0, uintptr(family), uintptr(class), 0)
		switch windows.Errno(uint32(r)) {
		case windows.ERROR_SUCCESS:
			return b, nil // the row count bounds the parse; size is not documented on success
		case windows.ERROR_INSUFFICIENT_BUFFER:
			continue
		default:
			return nil, fmt.Errorf("sockets: %s: %w", proc.Name, windows.Errno(uint32(r)))
		}
	}
	return nil, fmt.Errorf("sockets: %s: table keeps growing", proc.Name)
}
