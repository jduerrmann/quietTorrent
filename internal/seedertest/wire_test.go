package seedertest

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"

	"github.com/anacrolix/torrent/bencode"
)

// Message IDs from BEP 3, 5, 6, 10 and 52, written from the specifications
// rather than taken from the library under test.
const (
	msgChoke         = 0
	msgUnchoke       = 1
	msgInterested    = 2
	msgNotInterested = 3
	msgHave          = 4
	msgBitfield      = 5
	msgRequest       = 6
	msgPiece         = 7
	msgCancel        = 8
	msgPort          = 9
	msgSuggest       = 13
	msgHaveAll       = 14
	msgHaveNone      = 15
	msgReject        = 16
	msgAllowedFast   = 17
	msgExtended      = 20
	msgHashRequest   = 21
	msgHashes        = 22
	msgHashReject    = 23
)

var msgNames = map[byte]string{
	msgChoke: "choke", msgUnchoke: "unchoke", msgInterested: "interested",
	msgNotInterested: "not interested", msgHave: "have", msgBitfield: "bitfield",
	msgRequest: "request", msgPiece: "piece", msgCancel: "cancel", msgPort: "port",
	msgSuggest: "suggest", msgHaveAll: "have all", msgHaveNone: "have none",
	msgReject: "reject", msgAllowedFast: "allowed fast", msgExtended: "extended",
	msgHashRequest: "hash request", msgHashes: "hashes", msgHashReject: "hash reject",
}

func msgName(id byte) string {
	if n, ok := msgNames[id]; ok {
		return n
	}
	return "unknown"
}

const (
	protocolString = "BitTorrent protocol"
	handshakeLen   = 1 + len(protocolString) + 8 + 20 + 20
	// maxFrame lets a piece or bitfield be read and named before it is judged;
	// anything longer is reported as oversized and stops the parse.
	maxFrame = 1<<20 + 13
)

// wantReserved is the extension-protocol bit (BEP 10, byte 5 value 0x10) and
// nothing else (engineering standards §4).
var wantReserved = [8]byte{5: 0x10}

type handshake struct {
	Reserved [8]byte
	InfoHash [20]byte
	PeerID   [20]byte
}

func readHandshake(r io.Reader) (handshake, error) {
	var b [handshakeLen]byte
	var h handshake
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return h, err
	}
	if int(b[0]) != len(protocolString) || string(b[1:20]) != protocolString {
		return h, errors.New("not a BitTorrent handshake")
	}
	copy(h.Reserved[:], b[20:28])
	copy(h.InfoHash[:], b[28:48])
	copy(h.PeerID[:], b[48:68])
	return h, nil
}

type frame struct {
	KeepAlive bool
	ID        byte
	Payload   []byte
}

// Len is the frame's size on the wire, length prefix included.
func (f frame) Len() int {
	if f.KeepAlive {
		return 4
	}
	return 5 + len(f.Payload)
}

var errOversized = errors.New("frame longer than any allowlisted message")

func readFrame(r io.Reader) (frame, error) {
	var lb [4]byte
	if _, err := io.ReadFull(r, lb[:]); err != nil {
		return frame{}, err
	}
	n := binary.BigEndian.Uint32(lb[:])
	if n == 0 {
		return frame{KeepAlive: true}, nil
	}
	if n > maxFrame {
		return frame{}, errOversized
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return frame{}, err
	}
	return frame{ID: b[0], Payload: b[1:]}, nil
}

func checkHandshake(h handshake) []string {
	if h.Reserved != wantReserved {
		return []string{fmt.Sprintf("reserved bytes %x, want %x", h.Reserved, wantReserved)}
	}
	return nil
}

// checker judges the frames one client connection sends against the
// outgoing allowlist of engineering standards §4. UtMetadataID is the
// extended ID the test peer assigned to ut_metadata in its own handshake.
type checker struct {
	UtMetadataID byte
}

func (c checker) check(f frame) []string {
	if f.KeepAlive {
		return nil
	}
	switch f.ID {
	case msgInterested, msgNotInterested:
		return wantLen(f, 0)
	case msgRequest, msgCancel:
		return wantLen(f, 12)
	case msgExtended:
		return c.checkExtended(f.Payload)
	}
	return []string{fmt.Sprintf("message id %d (%s)", f.ID, msgName(f.ID))}
}

func wantLen(f frame, n int) []string {
	if len(f.Payload) != n {
		return []string{fmt.Sprintf("%s with %d payload bytes, want %d", msgName(f.ID), len(f.Payload), n)}
	}
	return nil
}

func (c checker) checkExtended(p []byte) []string {
	if len(p) == 0 {
		return []string{"extended message without extended id"}
	}
	switch {
	case p[0] == 0:
		return checkExtHandshake(p[1:])
	case c.UtMetadataID != 0 && p[0] == c.UtMetadataID:
		return checkUtMetadata(p[1:])
	}
	return []string{fmt.Sprintf("extended id %d (not assigned to ut_metadata)", p[0])}
}

// checkExtHandshake allows exactly {m: {ut_metadata: n}} with 0 < n < 256,
// the owner's decision of 2026-11-28 for package 03.
func checkExtHandshake(p []byte) []string {
	var d map[string]any
	if err := bencode.Unmarshal(p, &d); err != nil {
		return []string{"extended handshake is not a bencoded dict: " + err.Error()}
	}
	var out []string
	for _, k := range sortedKeys(d) {
		if k != "m" {
			out = append(out, fmt.Sprintf("extended handshake key %q", k))
		}
	}
	m, ok := d["m"].(map[string]any)
	if !ok {
		return append(out, "extended handshake without dict m")
	}
	for _, k := range sortedKeys(m) {
		if k != "ut_metadata" {
			out = append(out, fmt.Sprintf("extended handshake advertises %q", k))
		}
	}
	if id, ok := m["ut_metadata"].(int64); !ok || id <= 0 || id > 255 {
		out = append(out, fmt.Sprintf("ut_metadata id %v, want 1..255", m["ut_metadata"]))
	}
	return out
}

// checkUtMetadata allows only a BEP 9 request: {msg_type: 0, piece: n}.
func checkUtMetadata(p []byte) []string {
	var d map[string]any
	err := bencode.Unmarshal(p, &d)
	var trailing bencode.ErrUnusedTrailingBytes
	if errors.As(err, &trailing) {
		return []string{"ut_metadata message with trailing bytes (metadata data)"}
	}
	if err != nil {
		return []string{"ut_metadata message is not a bencoded dict: " + err.Error()}
	}
	var out []string
	for _, k := range sortedKeys(d) {
		if k != "msg_type" && k != "piece" {
			out = append(out, fmt.Sprintf("ut_metadata key %q", k))
		}
	}
	if t, ok := d["msg_type"].(int64); !ok || t != 0 {
		out = append(out, fmt.Sprintf("ut_metadata msg_type %v, want 0 (request)", d["msg_type"]))
	}
	if n, ok := d["piece"].(int64); !ok || n < 0 {
		out = append(out, fmt.Sprintf("ut_metadata piece %v", d["piece"]))
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// encodeFrame builds a frame as a test peer sends it.
func encodeFrame(id byte, payload []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(1+len(payload)))
	b.WriteByte(id)
	b.Write(payload)
	return b.Bytes()
}

func encodeExtended(extID byte, payload []byte) []byte {
	return encodeFrame(msgExtended, append([]byte{extID}, payload...))
}

func encodeHandshake(reserved [8]byte, infoHash, peerID [20]byte) []byte {
	b := make([]byte, 0, handshakeLen)
	b = append(b, byte(len(protocolString)))
	b = append(b, protocolString...)
	b = append(b, reserved[:]...)
	b = append(b, infoHash[:]...)
	return append(b, peerID[:]...)
}

// u32s encodes big-endian 32-bit fields such as request index, begin, length.
func u32s(vs ...uint32) []byte {
	b := make([]byte, 4*len(vs))
	for i, v := range vs {
		binary.BigEndian.PutUint32(b[4*i:], v)
	}
	return b
}
