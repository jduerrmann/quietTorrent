package seedertest

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func parseOne(t *testing.T, b []byte) frame {
	t.Helper()
	f, err := readFrame(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

const testUtMetadataID = 3

func TestAllowlistAcceptsEveryAllowedMessage(t *testing.T) {
	c := checker{UtMetadataID: testUtMetadataID}
	cases := map[string][]byte{
		"keep-alive":         {0, 0, 0, 0},
		"interested":         encodeFrame(msgInterested, nil),
		"not interested":     encodeFrame(msgNotInterested, nil),
		"request":            encodeFrame(msgRequest, u32s(1, 0, 16384)),
		"cancel":             encodeFrame(msgCancel, u32s(1, 0, 16384)),
		"extended handshake": encodeExtended(0, []byte("d1:md11:ut_metadatai2eee")),
		"ut_metadata request": encodeExtended(testUtMetadataID,
			[]byte("d8:msg_typei0e5:piecei0ee")),
	}
	for name, b := range cases {
		if v := c.check(parseOne(t, b)); len(v) != 0 {
			t.Errorf("%s: unexpected violations %v", name, v)
		}
	}
}

// TestAllowlistRejectsEveryOtherMessageID walks all 256 IDs, so a message
// type no specification names yet is rejected too.
func TestAllowlistRejectsEveryOtherMessageID(t *testing.T) {
	allowed := map[byte]bool{msgInterested: true, msgNotInterested: true,
		msgRequest: true, msgCancel: true, msgExtended: true}
	c := checker{UtMetadataID: testUtMetadataID}
	for id := 0; id < 256; id++ {
		if allowed[byte(id)] {
			continue
		}
		v := c.check(frame{ID: byte(id), Payload: []byte{0, 0, 0, 1}})
		if len(v) != 1 || !strings.HasPrefix(v[0], "message id ") {
			t.Errorf("id %d: got %v, want one message-id violation", id, v)
		}
	}
}

func TestAllowlistRejectsWrongLengths(t *testing.T) {
	c := checker{UtMetadataID: testUtMetadataID}
	for name, f := range map[string]frame{
		"interested with payload": {ID: msgInterested, Payload: []byte{1}},
		"short request":           {ID: msgRequest, Payload: u32s(1, 0)},
		"long cancel":             {ID: msgCancel, Payload: u32s(1, 0, 2, 3)},
		"empty extended":          {ID: msgExtended},
	} {
		if v := c.check(f); len(v) == 0 {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestAllowlistRejectsOtherExtendedMessages(t *testing.T) {
	c := checker{UtMetadataID: testUtMetadataID}
	cases := map[string]struct {
		payload []byte
		want    string
	}{
		"unassigned extended id": {append([]byte{7}, "de"...), "extended id 7"},
		"ut_metadata data": {append([]byte{testUtMetadataID},
			"d8:msg_typei1e5:piecei0e10:total_sizei5ee12345"...), "trailing bytes"},
		"ut_metadata reject": {append([]byte{testUtMetadataID},
			"d8:msg_typei2e5:piecei0ee"...), "msg_type 2"},
		"ut_metadata extra key": {append([]byte{testUtMetadataID},
			"d8:msg_typei0e5:piecei0e10:total_sizei5ee"...), `key "total_size"`},
		"handshake with v": {append([]byte{0},
			"d1:md11:ut_metadatai2ee1:v3:abce"...), `key "v"`},
		"handshake with metadata_size": {append([]byte{0},
			"d1:md11:ut_metadatai2ee13:metadata_sizei9ee"...), `"metadata_size"`},
		"handshake advertising ut_holepunch": {append([]byte{0},
			"d1:md12:ut_holepunchi4e11:ut_metadatai2eee"...), `advertises "ut_holepunch"`},
		"handshake advertising disabled ut_pex": {append([]byte{0},
			"d1:md11:ut_metadatai2e6:ut_pexi0eee"...), `advertises "ut_pex"`},
		"handshake without ut_metadata": {append([]byte{0}, "d1:mdee"...), "ut_metadata id"},
		"handshake not a dict":          {append([]byte{0}, "i1e"...), "not a bencoded dict"},
	}
	for name, tc := range cases {
		v := c.check(frame{ID: msgExtended, Payload: tc.payload})
		if !strings.Contains(strings.Join(v, "; "), tc.want) {
			t.Errorf("%s: got %v, want a violation containing %q", name, v, tc.want)
		}
	}
}

func TestAllowlistRejectsUtMetadataWithoutAssignedID(t *testing.T) {
	v := checker{}.check(frame{ID: msgExtended, Payload: append([]byte{testUtMetadataID}, "d8:msg_typei0e5:piecei0ee"...)})
	if len(v) != 1 {
		t.Fatalf("got %v, want one violation", v)
	}
}

func TestHandshakeAllowsOnlyTheExtensionBit(t *testing.T) {
	var ih, id [20]byte
	for name, tc := range map[string]struct {
		reserved [8]byte
		ok       bool
	}{
		"extension protocol only": {[8]byte{5: 0x10}, true},
		"plus fast extension":     {[8]byte{5: 0x10, 7: 0x04}, false},
		"plus DHT":                {[8]byte{5: 0x10, 7: 0x01}, false},
		"plus BEP 52 v2 bit":      {[8]byte{5: 0x10, 7: 0x10}, false},
		"nothing":                 {[8]byte{}, false},
	} {
		h, err := readHandshake(bytes.NewReader(encodeHandshake(tc.reserved, ih, id)))
		if err != nil {
			t.Fatal(err)
		}
		if got := len(checkHandshake(h)) == 0; got != tc.ok {
			t.Errorf("%s: ok=%v, want %v", name, got, tc.ok)
		}
	}
}

func TestReadHandshakeRejectsOtherProtocols(t *testing.T) {
	b := encodeHandshake([8]byte{}, [20]byte{}, [20]byte{})
	b[1] = 'X'
	if _, err := readHandshake(bytes.NewReader(b)); err == nil {
		t.Fatal("accepted a handshake with another protocol string")
	}
}

func TestReadFrameStopsAtOversizedFrames(t *testing.T) {
	b := u32s(maxFrame + 1)
	if _, err := readFrame(bytes.NewReader(b)); !errors.Is(err, errOversized) {
		t.Fatalf("got %v, want errOversized", err)
	}
}

func TestFrameLenCountsThePrefix(t *testing.T) {
	if n := parseOne(t, encodeFrame(msgRequest, u32s(1, 2, 3))).Len(); n != 17 {
		t.Fatalf("request frame length %d, want 17", n)
	}
}
