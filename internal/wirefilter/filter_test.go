package wirefilter

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// Expected bytes are written from BEP 3 (handshake, message IDs, lengths) and
// BEP 9/10 (extended messages), not taken from the fork's encoder.

func handshake(reserved [8]byte) []byte {
	b := []byte{19}
	b = append(b, "BitTorrent protocol"...)
	b = append(b, reserved[:]...)
	b = append(b, bytes.Repeat([]byte{0xAA}, 20)...) // info hash
	b = append(b, bytes.Repeat([]byte{0xBB}, 20)...) // peer ID
	return b
}

var extBit = [8]byte{5: 0x10}

func frame(id byte, payload ...byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(1+len(payload)))
	return append(append(b, id), payload...)
}

func extended(extID byte, payload string) []byte {
	return frame(20, append([]byte{extID}, payload...)...)
}

func u32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

func cat(bs ...[]byte) []byte {
	var out []byte
	for _, b := range bs {
		out = append(out, b...)
	}
	return out
}

var (
	keepAlive    = []byte{0, 0, 0, 0}
	interested   = frame(2)
	uninterested = frame(3)
	request      = frame(6, cat(u32(1), u32(16384), u32(16384))...)
	cancel       = frame(8, cat(u32(1), u32(16384), u32(16384))...)
	extHandshake = extended(0, "d1:md11:ut_metadatai1eee")
	metaRequest  = extended(2, "d8:msg_typei0e5:piecei3ee")
)

// afterHandshake returns a filter that has already passed a valid handshake.
func afterHandshake(t *testing.T) *Filter {
	t.Helper()
	f := New()
	out, err := f.Check(handshake(extBit))
	if err != nil || len(out) != 68 {
		t.Fatalf("valid handshake: out %d bytes, err %v", len(out), err)
	}
	return f
}

func mustPass(t *testing.T, f *Filter, in []byte) {
	t.Helper()
	out, err := f.Check(in)
	if err != nil {
		t.Fatalf("allowed bytes refused: %v", err)
	}
	if !bytes.Equal(out, in) {
		t.Fatalf("allowed bytes changed: got %x, want %x", out, in)
	}
}

func mustRefuse(t *testing.T, f *Filter, in []byte, wantOut []byte) {
	t.Helper()
	out, err := f.Check(in)
	var v *Violation
	if !errors.As(err, &v) {
		t.Fatalf("forbidden bytes: err %v, want a *Violation", err)
	}
	if !bytes.Equal(out, wantOut) {
		t.Fatalf("released before the violation: got %x, want %x", out, wantOut)
	}
}

func TestHandshakeWithOnlyTheExtensionBitPasses(t *testing.T) {
	mustPass(t, New(), handshake(extBit))
}

func TestHandshakeWithAnyOtherReservedBitIsRefusedAtThatByte(t *testing.T) {
	for _, r := range [][8]byte{
		{5: 0x10, 7: 0x01},       // DHT
		{5: 0x10, 7: 0x04},       // fast extension
		{},                       // no extension bit
		{0: 0x80, 5: 0x10},       // unknown bit
		{5: 0x10 | 0x01, 7: 0x0}, // extra bit in the extension byte
	} {
		hs := handshake(r)
		bad := 20
		for hs[bad] == handshake(extBit)[bad] {
			bad++
		}
		mustRefuse(t, New(), hs, hs[:bad])
	}
}

func TestHandshakeWithAnotherProtocolIsRefused(t *testing.T) {
	hs := handshake(extBit)
	hs[0] = 18
	mustRefuse(t, New(), hs, nil)
	hs = handshake(extBit)
	hs[5] = 'X'
	mustRefuse(t, New(), hs, hs[:5])
}

func TestHandshakeIsReleasedByteByByte(t *testing.T) {
	// The fork may write the handshake in parts and wait for the peer before
	// the rest, so a partial handshake must not be held back.
	f := New()
	hs := handshake(extBit)
	for i := range hs {
		mustPass(t, f, hs[i:i+1])
	}
}

func TestAllowedFramesPass(t *testing.T) {
	f := afterHandshake(t)
	for _, b := range [][]byte{keepAlive, interested, uninterested, request, cancel, extHandshake, metaRequest} {
		mustPass(t, f, b)
	}
}

func TestSeveralFramesInOneWritePass(t *testing.T) {
	mustPass(t, afterHandshake(t), cat(extHandshake, interested, request, request, keepAlive))
}

func TestHandshakeAndFramesInOneWritePass(t *testing.T) {
	mustPass(t, New(), cat(handshake(extBit), extHandshake, interested))
}

func TestForbiddenMessageIDsAreRefusedWithoutReleasingTheirBytes(t *testing.T) {
	cases := map[string][]byte{
		"choke":          frame(0),
		"unchoke":        frame(1),
		"have":           frame(4, u32(7)...),
		"bitfield":       frame(5, 0xFF),
		"piece":          frame(7, cat(u32(0), u32(0), []byte("data"))...),
		"port":           frame(9, 0x1A, 0xE1),
		"hash request":   frame(21, bytes.Repeat([]byte{1}, 48)...),
		"suggest":        frame(13, u32(1)...),
		"have all":       frame(14),
		"have none":      frame(15),
		"reject":         frame(16, cat(u32(1), u32(0), u32(16384))...),
		"allowed fast":   frame(17, u32(1)...),
		"unknown id 99":  frame(99),
		"unknown id 255": frame(255, 1, 2, 3),
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			f := afterHandshake(t)
			mustRefuse(t, f, cat(interested, b, uninterested), interested)
		})
	}
}

func TestAllowedIDsWithTheWrongLengthAreRefused(t *testing.T) {
	cases := map[string][]byte{
		"interested with payload": frame(2, 0),
		"request too short":       frame(6, cat(u32(1), u32(0))...),
		"request too long":        frame(6, cat(u32(1), u32(0), u32(16384), u32(0))...),
		"cancel too short":        frame(8, u32(1)...),
		"extended without id":     frame(20),
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) { mustRefuse(t, afterHandshake(t), b, nil) })
	}
}

func TestExtendedHandshakeMustBeExactlyUtMetadata(t *testing.T) {
	cases := map[string]string{
		"client version":     "d1:md11:ut_metadatai1ee1:v4:teste",
		"metadata size":      "d1:md11:ut_metadatai1ee13:metadata_sizei100ee",
		"encryption flag":    "d1:ei0e1:md11:ut_metadatai1eee",
		"reqq":               "d1:md11:ut_metadatai1ee4:reqqi250ee",
		"yourip":             "d1:md11:ut_metadatai1ee6:youripi4:\x7f\x00\x00\x01e",
		"pex advertised":     "d1:md11:ut_metadatai1e6:ut_pexi2eee",
		"holepunch":          "d1:md12:ut_holepunchi2e11:ut_metadatai1eee",
		"empty m":            "d1:mdee",
		"id zero":            "d1:md11:ut_metadatai0eee",
		"id above 255":       "d1:md11:ut_metadatai256eee",
		"leading zero":       "d1:md11:ut_metadatai01eee",
		"negative id":        "d1:md11:ut_metadatai-1eee",
		"trailing bytes":     "d1:md11:ut_metadatai1eeex",
		"truncated":          "d1:md11:ut_metadatai1e",
		"not a dict":         "le",
		"metadata misspelt":  "d1:md11:ut_metadataI1eee",
		"string id":          "d1:md11:ut_metadata1:1ee",
		"m holds a list":     "d1:mlee",
		"two m keys":         "d1:md11:ut_metadatai1ee1:md11:ut_metadatai1eee",
		"upload_only":        "d1:md11:ut_metadatai1ee11:upload_onlyi1ee",
		"port":               "d1:md11:ut_metadatai1ee1:pi6881ee",
		"empty payload":      "",
		"metadata size only": "d13:metadata_sizei100ee",
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) { mustRefuse(t, afterHandshake(t), extended(0, p), nil) })
	}
	for _, p := range []string{"d1:md11:ut_metadatai1eee", "d1:md11:ut_metadatai3eee", "d1:md11:ut_metadatai255eee"} {
		mustPass(t, afterHandshake(t), extended(0, p))
	}
}

func TestExtendedMessagesMustBeAMetadataRequest(t *testing.T) {
	// The peer chooses the ID it wants ut_metadata messages under, so the
	// filter judges the payload: only a BEP 9 request may leave.
	cases := map[string]string{
		"metadata data":   "d8:msg_typei1e5:piecei0e10:total_sizei100ee" + "xxxx",
		"metadata reject": "d8:msg_typei2e5:piecei0ee",
		"extra key":       "d8:msg_typei0e5:piecei0e10:total_sizei100ee",
		"keys reordered":  "d5:piecei0e8:msg_typei0ee",
		"negative piece":  "d8:msg_typei0e5:piecei-1ee",
		"leading zero":    "d8:msg_typei0e5:piecei01ee",
		"pex":             "d5:added6:\x7f\x00\x00\x01\x1a\xe1e",
		"holepunch":       "\x00\x00\x7f\x00\x00\x01\x1a\xe1",
		"trailing bytes":  "d8:msg_typei0e5:piecei0eex",
		"empty":           "",
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) { mustRefuse(t, afterHandshake(t), extended(2, p), nil) })
	}
	for _, p := range []string{"d8:msg_typei0e5:piecei0ee", "d8:msg_typei0e5:piecei639ee"} {
		mustPass(t, afterHandshake(t), extended(3, p))
	}
}

func TestAFrameSplitAcrossWritesIsReleasedWhenComplete(t *testing.T) {
	f := afterHandshake(t)
	out, err := f.Check(request[:7])
	if err != nil || len(out) != 0 {
		t.Fatalf("partial frame: out %x, err %v; want nothing released yet", out, err)
	}
	mustPass(t, f, nil) // an empty write releases nothing
	out, err = f.Check(request[7:])
	if err != nil || !bytes.Equal(out, request) {
		t.Fatalf("completed frame: out %x, err %v; want the whole frame", out, err)
	}
}

func TestAForbiddenIDIsRefusedBeforeItsPayloadArrives(t *testing.T) {
	f := afterHandshake(t)
	piece := frame(7, cat(u32(0), u32(0), bytes.Repeat([]byte{1}, 16384))...)
	mustRefuse(t, f, piece[:5], nil)
}

func TestAnOversizedLengthIsRefusedFromTheHeader(t *testing.T) {
	// An extended frame above the cap is refused before its payload is buffered.
	mustRefuse(t, afterHandshake(t), u32(1<<20), nil)
	mustRefuse(t, afterHandshake(t), u32(0xFFFFFFFF), nil)
	mustRefuse(t, afterHandshake(t), cat(u32(2+maxExtendedPayload+1), []byte{20, 0}), nil)
}

func TestAfterAViolationNothingPassesAnyMore(t *testing.T) {
	f := afterHandshake(t)
	mustRefuse(t, f, frame(4, u32(1)...), nil)
	mustRefuse(t, f, interested, nil)
	mustRefuse(t, f, keepAlive, nil)
}

func TestTheViolationNamesOnlyTheMessageType(t *testing.T) {
	f := afterHandshake(t)
	_, err := f.Check(frame(4, u32(12345)...))
	if err == nil || err.Error() != "wirefilter: have not allowed" {
		t.Fatalf("got %v, want the message type and nothing else", err)
	}
}
