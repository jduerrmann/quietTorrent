//go:build windows

package seedertest

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// dialerPackages are module-relative slash paths that may import network
// packages: only the VPN-bound dialer (knowledge-base/tech/tech-vpn-net.md).
var dialerPackages = []string{"internal/vpnnet"}

// coveredForkCall is a fork call site that stays by decision.
type coveredForkCall struct {
	count  int // how often the symbol appears in the file; a new one fails the check
	reason string
}

// coveredForkCalls are keyed by module-relative path + " " + symbol. "Off"
// means swarm.NewConfig switches the path off and the OS socket list catches
// any use; "hook" means the value is built around a hook the fork requires.
var coveredForkCalls = map[string]coveredForkCall{
	"tracker/udp/socket.go net.ResolveUDPAddr": {1, "process-wide resolver (knowledge-base/decisions/process-wide-resolver.md)"},
	"bep14.go net.ResolveUDPAddr":              {2, "off: local service discovery, only with LocalServiceDiscovery set"},
	"bep14.go net.ListenMulticastUDP":          {1, "off: local service discovery"},
	"bep14.go net.DialUDP":                     {2, "off: local service discovery"},
	"client.go http.Client":                    {1, "hook: transport dials through the required HTTPDialContext"},
	"client.go http.Transport":                 {1, "hook: DialContext is the required HTTPDialContext"},
	"tracker/http/client.go http.Client":       {1, "hook: transport dials through the required TrackerDialContext"},
	"tracker/http/client.go http.Transport":    {1, "hook: DialContext is the required TrackerDialContext"},
	"wstracker.go http.Client":                 {1, "off: WebTorrent trackers (DisableWebtorrent); dials through TrackerDialContext"},
	"wstracker.go http.Transport":              {1, "off: WebTorrent trackers"},
	"dialer/dialer.go net.Dialer":              {1, "off: built-in TCP dialer (DisableTCP)"},
	"dialer/socks5.go net.Dialer":              {1, "off: SOCKS5 proxy dialer, never configured"},
	"socket.go net.ListenConfig":               {1, "off: built-in TCP listener (DisableTCP, no listener)"},
	"socket.go net.Dialer":                     {1, "off: built-in TCP dialer (DisableTCP)"},
}

// forbiddenImport reports whether our own code may not import path.
func forbiddenImport(path string) bool {
	for _, p := range []string{"net/http", "net/rpc", "golang.org/x/net"} {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return path == "net" || path == "net/smtp" || path == "crypto/tls"
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test's working directory")
		}
		dir = parent
	}
}

func inDialerPackage(rel string) bool {
	dir := filepath.ToSlash(filepath.Dir(rel))
	for _, d := range dialerPackages {
		if dir == d || strings.HasPrefix(dir, d+"/") {
			return true
		}
	}
	return false
}

func TestOurModuleImportsNoNetworkPackages(t *testing.T) {
	root := moduleRoot(t)
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (strings.HasPrefix(name, ".") || name == "knowledge-base" || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if inDialerPackage(rel) {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); forbiddenImport(p) {
				found = append(found, fmt.Sprintf("%s: import %q", rel, p))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reportFindings(t, "network imports outside the dialer packages", found)
}

func reportFindings(t *testing.T, title string, found []string) {
	t.Helper()
	if len(found) == 0 {
		return
	}
	sort.Strings(found)
	t.Errorf("%s:\n%s", title, strings.Join(found, "\n"))
}

// ---- fork symbol check ----

type forkFinding struct {
	Line   int
	Symbol string
}

var (
	// netTypes are type names that match the call prefixes but are plain type uses.
	netTypes    = map[string]bool{"Dialer": true, "Listener": true, "ListenConfig": true, "Resolver": true}
	netBuilders = map[string]bool{"Dialer": true, "ListenConfig": true, "Resolver": true}
	httpSymbols = map[string]bool{"DefaultClient": true, "DefaultTransport": true, "Get": true, "Post": true, "PostForm": true, "Head": true}
	// httpBuilders are the fallbacks the library builds when a hook is nil.
	httpBuilders = map[string]bool{"Client": true, "Transport": true}
)

func hasNetCallPrefix(name string) bool {
	for _, p := range []string{"Dial", "Listen", "Lookup", "Resolve"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// localImportNames returns the file-local names of the imports "net" and "net/http".
func localImportNames(f *ast.File) (netName, httpName string) {
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if p != "net" && p != "net/http" {
			continue
		}
		name := p[strings.LastIndex(p, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "_" || name == "." {
			continue
		}
		if p == "net" {
			netName = name
		} else {
			httpName = name
		}
	}
	return netName, httpName
}

// findForkSocketUses lists dial, listen, lookup and default-HTTP-client uses in one file.
func findForkSocketUses(fset *token.FileSet, f *ast.File) []forkFinding {
	netName, httpName := localImportNames(f)
	sel := func(e ast.Expr, pkg string) (string, bool) {
		s, ok := e.(*ast.SelectorExpr)
		if !ok || pkg == "" {
			return "", false
		}
		id, ok := s.X.(*ast.Ident)
		return s.Sel.Name, ok && id.Name == pkg
	}
	var out []forkFinding
	add := func(n ast.Node, sym string) {
		out = append(out, forkFinding{fset.Position(n.Pos()).Line, sym})
	}
	// builder reports a value of a socket-making type: net.Dialer & co. or http.Client/Transport.
	builder := func(n ast.Node, typ ast.Expr) {
		if name, ok := sel(typ, netName); ok && netBuilders[name] {
			add(n, "net."+name)
		} else if name, ok := sel(typ, httpName); ok && httpBuilders[name] {
			add(n, "http."+name)
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if name, ok := sel(x, netName); ok && hasNetCallPrefix(name) && !netTypes[name] {
				add(x, "net."+name)
			} else if name, ok := sel(x, httpName); ok && httpSymbols[name] {
				add(x, "http."+name)
			}
		case *ast.CompositeLit:
			builder(x, x.Type)
		case *ast.ValueSpec:
			if x.Type != nil && len(x.Values) == 0 {
				builder(x, x.Type) // var d net.Dialer is usable without a literal
			}
		case *ast.CallExpr:
			if fn, ok := x.Fun.(*ast.Ident); ok && fn.Name == "new" && len(x.Args) == 1 {
				builder(x, x.Args[0])
			}
		}
		return true
	})
	return out
}

func TestFindForkSocketUses(t *testing.T) {
	const src = `package p

import (
	stdnet "net"
	web "net/http"
)

func f(l stdnet.Listener, d stdnet.Dialer) {
	c, _ := stdnet.Dial("tcp", "x")
	_ = c
	_ = &stdnet.Dialer{}
	_ = new(stdnet.Resolver)
	_ = web.DefaultClient
	var dd stdnet.Dialer
	_ = &web.Transport{}
	var hc *web.Client
	_, _ = dd, hc
}
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range findForkSocketUses(fset, f) {
		got = append(got, fmt.Sprintf("%d:%s", x.Line, x.Symbol))
	}
	want := "9:net.Dial 11:net.Dialer 12:net.Resolver 13:http.DefaultClient 14:net.Dialer 15:http.Transport"
	if strings.Join(got, " ") != want {
		t.Errorf("findings = %v, want %s (parameter types and a pointer var must not match)", got, want)
	}
}

func TestForkOpensNoSocketsOutsideHooks(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	const tmpl = `{{if .Module}}{{.Module.Path}}|{{.Module.Dir}}|{{.Dir}}|{{join .GoFiles ","}}{{end}}`
	// Everything our module links, plus the fork's root package in case nothing links it yet.
	cmd := exec.Command(goBin, "list", "-deps", "-f", tmpl, "./...", "github.com/anacrolix/torrent")
	cmd.Dir = moduleRoot(t)
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "GOPROXY=off", "GOTOOLCHAIN=local",
		"CGO_ENABLED=0", "GOOS=windows", "GOARCH=amd64")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}

	var found []string
	seen := map[string]int{}
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.Split(strings.TrimSpace(line), "|")
		if len(parts) != 4 || parts[0] != "github.com/anacrolix/torrent" || parts[3] == "" {
			continue
		}
		for _, name := range strings.Split(parts[3], ",") {
			path := filepath.Join(parts[2], name)
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			rel, _ := filepath.Rel(parts[1], path)
			rel = filepath.ToSlash(rel)
			for _, x := range findForkSocketUses(fset, f) {
				key := rel + " " + x.Symbol
				if _, ok := coveredForkCalls[key]; ok {
					seen[key]++
				} else {
					found = append(found, fmt.Sprintf("%s:%d: %s", rel, x.Line, x.Symbol))
				}
			}
		}
	}
	for key, c := range coveredForkCalls {
		if seen[key] != c.count {
			found = append(found, fmt.Sprintf("%s: %d sites, the exception names %d", key, seen[key], c.count))
		}
	}
	reportFindings(t, "fork opens sockets or resolves names outside the hooks", found)
}
