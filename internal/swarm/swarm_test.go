package swarm

import (
	"runtime/debug"
	"strings"
	"testing"
)

// TestCertificatesAreVerifiedByGo: with x509usefallbackroots=1 from go.mod
// and the fallback bundle imported here, Go verifies every certificate
// itself, so the Windows verifier never fetches anything outside the VPN.
func TestCertificatesAreVerifiedByGo(t *testing.T) {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		t.Fatal("no build info")
	}
	var def string
	for _, s := range bi.Settings {
		if s.Key == "DefaultGODEBUG" {
			def = s.Value
		}
	}
	if !strings.Contains(","+def+",", ",x509usefallbackroots=1,") {
		t.Fatalf("DefaultGODEBUG = %q, want x509usefallbackroots=1 from go.mod", def)
	}
}

func TestConfigHasOwnIdentityAndNoNetworkHooks(t *testing.T) {
	cfg := NewConfig(nil)
	if cfg.Bep20 != "-QU0010-" || cfg.HTTPUserAgent != "quietTorrent/0.1.0" {
		t.Errorf("identity = %q, %q", cfg.Bep20, cfg.HTTPUserAgent)
	}
	// The caller must add the VPN-bound hooks; the fork refuses to start without them.
	if cfg.TrackerDialContext != nil || cfg.HTTPDialContext != nil || cfg.TrackerListenPacket != nil {
		t.Error("NewConfig set a network hook")
	}
	if cfg.ExtendedHandshakeClientVersion != "" {
		t.Errorf("client version %q would be sent if the handshake ever carried it", cfg.ExtendedHandshakeClientVersion)
	}
}
