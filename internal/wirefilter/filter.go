// Package wirefilter is the fail-closed allowlist for every byte quietTorrent
// writes to a peer (knowledge-base/decisions/outgoing-frame-filter.md). It
// parses the stream on its own, sharing no code with the fork or the seeder
// test, and has no network code.
package wirefilter

import (
	"encoding/binary"
	"strconv"
	"strings"
)

// maxExtendedPayload caps how many bytes of one extended message are held
// while it is judged; both allowed payloads are far shorter.
const maxExtendedPayload = 64

// maxFrame is the longest allowed frame body: an extended message at the cap.
const maxFrame = 2 + maxExtendedPayload

const handshakeLen = 68

// handshakeFixed is the part of the BEP 3 handshake the filter checks: the
// protocol string and the reserved bytes with only the BEP 10 extension bit.
// Info hash and peer ID follow and are not judged.
var handshakeFixed = append(append([]byte{19}, "BitTorrent protocol"...), 0, 0, 0, 0, 0, 0x10, 0, 0)

// Violation reports a byte sequence outside the allowlist; it names the
// message type only, never addresses, hashes or payload.
type Violation struct{ What string }

func (v *Violation) Error() string { return "wirefilter: " + v.What + " not allowed" }

// Filter judges the byte stream one client writes to one peer. It is not
// safe for concurrent use; the caller serialises writes.
type Filter struct {
	hs  int    // handshake bytes passed so far
	buf []byte // bytes of frames not judged yet
	err error  // set once, then every check fails
}

func New() *Filter { return &Filter{} }

// Check consumes p and returns the bytes now known to be allowed, in order.
// Handshake bytes are released as soon as they are judged, frames once they
// are complete. On a violation it returns the bytes allowed before it and
// the error; from then on nothing passes and the connection must be closed.
func (f *Filter) Check(p []byte) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	var out []byte
	for len(p) > 0 && f.hs < handshakeLen {
		if f.hs < len(handshakeFixed) && p[0] != handshakeFixed[f.hs] {
			return out, f.fail(&Violation{"handshake"})
		}
		out = append(out, p[0])
		p = p[1:]
		f.hs++
	}
	f.buf = append(f.buf, p...)
	for {
		n, err := judge(f.buf)
		if err != nil {
			return out, f.fail(err)
		}
		if n == 0 {
			return out, nil
		}
		out = append(out, f.buf[:n]...)
		f.buf = f.buf[n:]
	}
}

func (f *Filter) fail(err error) error {
	f.err, f.buf = err, nil
	return err
}

// judge returns the length of the complete, allowed frame at the start of b,
// 0 if more bytes are needed, or the violation.
func judge(b []byte) (int, error) {
	if len(b) < 4 {
		return 0, nil
	}
	l := binary.BigEndian.Uint32(b)
	if l == 0 {
		return 4, nil // keep-alive
	}
	if len(b) < 5 {
		if l > maxFrame {
			return 0, &Violation{"oversized frame"}
		}
		return 0, nil
	}
	id := b[4]
	switch id {
	case 2, 3: // interested, not interested
		if l != 1 {
			return 0, &Violation{name(id) + " of wrong length"}
		}
	case 6, 8: // request, cancel
		if l != 13 {
			return 0, &Violation{name(id) + " of wrong length"}
		}
	case 20:
		if l < 2 || l > maxFrame {
			return 0, &Violation{"extended message of wrong length"}
		}
	default:
		return 0, &Violation{name(id)}
	}
	end := 4 + int(l)
	if len(b) < end {
		return 0, nil
	}
	if id == 20 {
		payload := string(b[6:end])
		if b[5] == 0 {
			if !extendedHandshake(payload) {
				return 0, &Violation{"extended handshake content"}
			}
		} else if !metadataRequest(payload) {
			return 0, &Violation{"extended message content"}
		}
	}
	return end, nil
}

// extendedHandshake accepts exactly the bencoded {m: {ut_metadata: n}} of
// engineering standards §4, with n a canonical integer from 1 to 255.
func extendedHandshake(p string) bool {
	n, ok := between(p, "d1:md11:ut_metadatai", "eee")
	return ok && canonical(n, 3) && atoi(n) >= 1 && atoi(n) <= 255
}

// metadataRequest accepts exactly a BEP 9 request {msg_type: 0, piece: n}.
func metadataRequest(p string) bool {
	n, ok := between(p, "d8:msg_typei0e5:piecei", "ee")
	return ok && canonical(n, 9)
}

func between(s, prefix, suffix string) (string, bool) {
	if !strings.HasPrefix(s, prefix) || !strings.HasSuffix(s, suffix) || len(s) < len(prefix)+len(suffix) {
		return "", false
	}
	return s[len(prefix) : len(s)-len(suffix)], true
}

// canonical reports whether s is a non-negative decimal of at most max
// digits without a leading zero, as bencode requires.
func canonical(s string, max int) bool {
	if s == "" || len(s) > max || (len(s) > 1 && s[0] == '0') {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

var names = map[byte]string{
	0: "choke", 1: "unchoke", 2: "interested", 3: "not interested", 4: "have", 5: "bitfield",
	6: "request", 7: "piece", 8: "cancel", 9: "port", 13: "suggest", 14: "have all",
	15: "have none", 16: "reject", 17: "allowed fast", 20: "extended message",
	21: "hash request", 22: "hashes", 23: "hash reject",
}

func name(id byte) string {
	if n, ok := names[id]; ok {
		return n
	}
	return "message id " + strconv.Itoa(int(id))
}
