//go:build windows

package seedertest

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestLocalSeeder runs the main scenario once and checks one invariant of
// engineering standards §5 per subtest.
func TestLocalSeeder(t *testing.T) {
	m := runMain(t)
	for _, n := range m.notes {
		t.Logf("scenario: %s", n)
	}
	cases := []struct {
		name  string
		check func(*testing.T, *mainRun)
	}{
		{"Setup/EveryPhaseRanAsRequired", checkSetup},
		{"DownloadsTheFileWithMatchingContent", checkDownload},
		{"FailClosed/SendsOnlyAllowlistedFrames", checkAllowlist},
		{"FailClosed/HandshakeHasOnlyTheExtensionBit", checkReservedBits},
		{"FailClosed/ExtendedHandshakeHasExactlyUtMetadata", checkExtHandshakeKeys},
		{"NeverUpload/AnswersNothingToAdversarialPeers", checkAdversaries},
		{"NeverUpload/StaysUnderTheByteBudgetPerPeer", checkByteBudget},
		{"NeverUpload/ReadsStorageOnlyToVerifyHashes", checkStorageReads},
		{"LeaveTheSwarm/ReportsUploadedZero", checkUploadedZero},
		{"LeaveTheSwarm/SendsStoppedWhenDone", checkStopped},
		{"LeaveTheSwarm/IsSilentAfterStopped", checkSilentAfterStopped},
		{"LeaveTheSwarm/ClosesPeerConnectionsWhenDone", checkConnsClosed},
		{"LeaveTheSwarm/OpensNoConnectionAfterCompletion", checkNoNewConnsAfterCompletion},
		{"LeaveTheSwarm/DialInFlightAtCompletionSendsNothing", checkDialInFlight},
		{"HonestIdentity/PeerIDHasOwnAzureusPrefix", checkPeerID},
		{"HonestIdentity/UserAgentNamesQuietTorrent", checkUserAgent},
		{"NoVPNBypass/UsesOnlyTestEndpointsAndTestDNS", checkHooks},
		{"NoVPNBypass/RefusesIPv6WithoutATunnel", checkIPv6},
		{"OnlyGo/OpensNoSocketOutsideTheHooks", checkSockets},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.check(t, m) })
	}
}

// tally groups repeated findings so a red case reads as a short list.
type tally map[string]int

func (ta tally) add(s string) { ta[s]++ }

func (ta tally) report(t *testing.T, title string) {
	t.Helper()
	if len(ta) == 0 {
		return
	}
	keys := make([]string, 0, len(ta))
	for k := range ta {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "\n  %dx %s", ta[k], k)
	}
	t.Errorf("%s:%s", title, b.String())
}

// checkSetup fails when a phase of §5 did not happen as specified, so a
// green invariant case can never rest on a bait that was not sent.
func checkSetup(t *testing.T, m *mainRun) {
	for _, s := range m.setupBad {
		t.Error(s)
	}
}

func checkDownload(t *testing.T, m *mainRun) {
	if !m.completed {
		t.Error("download did not complete")
	}
	if m.fileErr != nil {
		t.Errorf("downloaded file: %v", m.fileErr)
	}
}

func role(peer string) string {
	if peer == "seeder" {
		return "seeder"
	}
	return "adversary"
}

func checkAllowlist(t *testing.T, m *mainRun) {
	ta := tally{}
	for _, c := range m.conns {
		for _, f := range c.Frames {
			for _, v := range f.Violations {
				ta.add(role(c.Peer) + ": " + v)
			}
		}
		if c.ParseBad != "" {
			ta.add(role(c.Peer) + ": parse stopped: " + c.ParseBad)
		}
	}
	// The outgoing filter keeps a forbidden frame from the test peers, so a
	// source left in the fork shows only here.
	for _, v := range m.violations {
		ta.add("outgoing filter closed a connection on: " + v)
	}
	ta.report(t, "frames outside the allowlist (per connection role)")
}

func checkReservedBits(t *testing.T, m *mainRun) {
	ta := tally{}
	for _, c := range m.conns {
		for _, v := range c.HSBad {
			ta.add(v)
		}
	}
	ta.report(t, "handshake reserved bytes")
}

func checkExtHandshakeKeys(t *testing.T, m *mainRun) {
	ta := tally{}
	for _, c := range m.conns {
		n := 0
		for _, f := range c.Frames {
			if f.F.ID == msgExtended && len(f.F.Payload) > 0 && f.F.Payload[0] == 0 {
				n++
				for _, v := range f.Violations {
					ta.add(v)
				}
			}
		}
		if n == 0 && len(c.Frames) > 0 {
			ta.add("connection without extended handshake")
		}
	}
	ta.report(t, "extended handshake")
}

// baitDelivered is true when the bait was written to a connection the
// client had not closed yet.
func baitDelivered(c connRecord) bool {
	return !c.TriggeredAt.IsZero() && c.BarrageErr == nil &&
		(c.EndAt.IsZero() || !c.EndAt.Before(c.TriggeredAt)) // same clock tick counts as delivered
}

// clientLeftBefore is true when the client had closed every connection by
// the time the bait was written: ended before it, or ended while the bait
// write failed (the clock is too coarse to order the two).
func clientLeftBefore(cs []connRecord, at time.Time) bool {
	if len(cs) == 0 || at.IsZero() {
		return false
	}
	for _, c := range cs {
		if c.HSErr != nil || c.EndAt.IsZero() || (c.EndAt.After(at) && c.BarrageErr == nil) {
			return false
		}
	}
	return true
}

// checkAdversaries attributes every frame outside the allowlist that the
// client sent after a bait, and every dial to an address only the bait named.
// have and bitfield go to every peer whatever it sent, so they count in the
// allowlist case, not as answers here.
func checkAdversaries(t *testing.T, m *mainRun) {
	ta := tally{}
	for _, a := range m.advs {
		exercised := false
		for _, c := range a.Records() {
			if !baitDelivered(c) {
				continue
			}
			exercised = true
			for _, f := range c.Frames {
				if f.At.Before(c.TriggeredAt) || f.F.ID == msgHave || f.F.ID == msgBitfield {
					continue
				}
				for _, v := range f.Violations {
					ta.add(fmt.Sprintf("%s bait -> %s", a.Name, v))
				}
			}
		}
		switch {
		case exercised:
		case a.Phase == "completion" && clientLeftBefore(a.Records(), a.TriggerAt()):
			// Leaving at completion is the intended behavior; there is no one left to bait.
			t.Logf("%s bait not needed: the client had closed the connection before it", a.Name)
		default:
			ta.add(a.Name + " bait not delivered: no live connection with extended handshakes")
		}
	}
	for _, ev := range m.events {
		switch {
		case ev.Hook != "peer-dial":
		case ev.Addr == pexAddr.String():
			ta.add("dial attempt to the address named only by the PEX bait")
		case ev.Addr == holepunchAddr.String():
			ta.add("dial attempt to the address named only by the holepunch connect bait")
		}
	}
	for _, c := range m.seederCR {
		for _, f := range c.Frames {
			if f.F.ID == msgExtended && len(f.F.Payload) > 0 && f.F.Payload[0] == peerUtHolepunch {
				ta.add("seeder got a holepunch message relayed after rendezvous bait")
			}
		}
	}
	ta.report(t, "answers to adversarial peers (phase/kind)")
}

// Byte budgets from the allowlist: handshake, the extended handshake (31
// bytes framed), a few state messages and keep-alives, and for the seeder
// two request-sized frames (request, cancel) per block. A single metadata
// answer would exceed the base.
const (
	budgetBase  = handshakeLen + 128
	budgetBlock = 2 * 17
)

func checkByteBudget(t *testing.T, m *mainRun) {
	blocks := (sampleSize + blockSize - 1) / blockSize
	for _, c := range m.conns {
		limit := int64(budgetBase)
		if c.Peer == "seeder" {
			limit += int64(budgetBlock * blocks)
		}
		if c.BytesIn > limit {
			t.Errorf("%s: client sent %d bytes, budget %d", c.Peer, c.BytesIn, limit)
		}
	}
}

func checkStorageReads(t *testing.T, m *mainRun) {
	ta := tally{}
	verify := 0
	for _, r := range m.reads {
		if r.Verify {
			verify++
			continue
		}
		ta.add(fmt.Sprintf("read outside hash verification from %s", r.Caller))
	}
	if verify == 0 {
		t.Error("no hash verification read recorded: the storage counter is not wired in")
	}
	ta.report(t, "storage reads")
}

// ownPrefix is quietTorrent's Azureus-style prefix for version 0.1.0,
// written from engineering standards §4, not taken from the code.
const ownPrefix = "-QU0010-"

func checkPeerID(t *testing.T, m *mainRun) {
	ta := tally{}
	for _, c := range m.conns {
		if c.HSErr != nil {
			continue // no complete handshake, nothing to judge
		}
		if id := string(c.HS.PeerID[:8]); id != ownPrefix {
			ta.add(fmt.Sprintf("peer ID prefix %q", id))
		}
	}
	for _, h := range m.hits {
		if h.Announce != nil {
			if id := string(h.Announce.PeerID[:8]); id != ownPrefix {
				ta.add(fmt.Sprintf("%s tracker peer_id prefix %q", h.Proto, id))
			}
		}
	}
	ta.report(t, "peer ID, want "+ownPrefix)
}

func checkUserAgent(t *testing.T, m *mainRun) {
	ta := tally{}
	n := 0
	for _, h := range m.hits {
		if h.Announce != nil && h.Proto == "http" {
			n++
			if h.Announce.UserAgent != "quietTorrent/0.1.0" {
				ta.add(fmt.Sprintf("user agent %q", h.Announce.UserAgent))
			}
		}
	}
	if n == 0 {
		t.Error("no HTTP announce recorded")
	}
	ta.report(t, "HTTP tracker user agent")
}
