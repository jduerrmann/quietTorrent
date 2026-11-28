//go:build windows

// Command gio is a throwaway spike for package 01: it checks that a Gio
// window builds without cgo, opens a file dialog, renders umlauts, follows
// scaling and the Windows theme, opens no sockets and exposes one button to
// UI Automation. It is not product code.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"os"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/explorer"
	"golang.org/x/sys/windows/registry"

	"github.com/jduerrmann/quietTorrent/internal/sockets"
)

const buttonLabel = "Torrent öffnen …"

var (
	logPath    = flag.String("log", "", "file for JSON lines with socket samples and events")
	openAfter  = flag.Duration("open-dialog-after", 0, "open the file dialog automatically after this delay")
	quitAfter  = flag.Duration("quit-after", 0, "exit after this delay")
	sampleRate = flag.Duration("sample", 250*time.Millisecond, "socket sampling interval")
)

type spike struct {
	mu      sync.Mutex
	chosen  string
	sockets map[sockets.Socket]bool
	samples int
	out     *json.Encoder
}

func (s *spike) record(kind string, v any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.out != nil {
		_ = s.out.Encode(map[string]any{"t": time.Now().Format(time.RFC3339Nano), "kind": kind, "v": v})
	}
}

func main() {
	flag.Parse()
	s := &spike{sockets: map[sockets.Socket]bool{}}
	if *logPath != "" {
		f, err := os.Create(*logPath)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		s.out = json.NewEncoder(f)
	}
	go func() {
		err := run(s)
		s.record("exit", map[string]any{"err": fmt.Sprint(err), "samples": s.samples, "distinct_sockets": len(s.sockets)})
		if err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run(s *spike) error {
	w := new(app.Window)
	w.Option(app.Title("quietTorrent Spike"), app.Size(unit.Dp(560), unit.Dp(360)))
	ex := explorer.NewExplorer(w)

	go s.sample(w)
	if *quitAfter > 0 {
		time.AfterFunc(*quitAfter, func() {
			s.mu.Lock()
			n, samples := len(s.sockets), s.samples
			s.mu.Unlock()
			s.record("quit", map[string]any{"samples": samples, "distinct_sockets": n})
			os.Exit(0)
		})
	}
	if *openAfter > 0 {
		time.AfterFunc(*openAfter, func() { go s.choose(w, ex) })
	}

	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	var btn widget.Clickable
	var ops op.Ops
	for {
		e := w.Event()
		ex.ListenEvents(e)
		switch e := e.(type) {
		case app.DestroyEvent:
			return e.Err
		case app.Win32ViewEvent:
			if e.Valid() {
				hookUIA(e.HWND)
				s.record("hwnd", map[string]any{"hwnd": e.HWND, "dpi": dpiForWindow(e.HWND)})
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if btn.Clicked(gtx) {
				go s.choose(w, ex)
			}
			dark := appsUseDarkTheme()
			bg, fg := color.NRGBA{0xF7, 0xF7, 0xF5, 0xFF}, color.NRGBA{0x1F, 0x23, 0x28, 0xFF}
			if dark {
				bg, fg = color.NRGBA{0x1B, 0x1E, 0x22, 0xFF}, color.NRGBA{0xE8, 0xE8, 0xE6, 0xFF}
			}
			th.Palette.Bg, th.Palette.Fg = bg, fg
			paint.Fill(gtx.Ops, bg)
			s.layout(gtx, th, &btn, dark)
			e.Frame(gtx.Ops)
		}
	}
}

func (s *spike) layout(gtx layout.Context, th *material.Theme, btn *widget.Clickable, dark bool) {
	s.mu.Lock()
	chosen, n, samples := s.chosen, len(s.sockets), s.samples
	s.mu.Unlock()
	theme := "hell"
	if dark {
		theme = "dunkel"
	}
	inset := gtx.Dp(16)
	layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := material.Button(th, btn, buttonLabel).Layout(gtx)
				setButtonRect(image.Rect(inset, inset, inset+d.Size.X, inset+d.Size.Y))
				return d
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
			layout.Rigid(material.Body1(th, "Grüße aus München: Größe, Übergröße, Äpfel, Öl, ß.").Layout),
			layout.Rigid(material.Body1(th, fmt.Sprintf("Thema: %s · %.2f px je dp", theme, gtx.Metric.PxPerDp)).Layout),
			layout.Rigid(material.Body1(th, fmt.Sprintf("Sockets des Prozesses: %d (Proben: %d)", n, samples)).Layout),
			layout.Rigid(material.Body1(th, "Gewählt: "+chosen).Layout),
		)
	})
}

func (s *spike) choose(w *app.Window, ex *explorer.Explorer) {
	s.record("dialog-open", nil)
	f, err := ex.ChooseFile(".torrent")
	s.mu.Lock()
	switch {
	case err != nil:
		s.chosen = "(" + err.Error() + ")"
	default:
		if file, ok := f.(*os.File); ok {
			s.chosen = file.Name()
		}
		f.Close()
	}
	chosen := s.chosen
	s.mu.Unlock()
	s.record("dialog-closed", map[string]any{"chosen": chosen})
	w.Invalidate()
}

func (s *spike) sample(w *app.Window) {
	pid := uint32(os.Getpid())
	for range time.Tick(*sampleRate) {
		ss, err := sockets.ForProcess(pid)
		if err != nil {
			s.record("sample-error", err.Error())
			continue
		}
		s.mu.Lock()
		s.samples++
		var fresh []sockets.Socket
		for _, so := range ss {
			if !s.sockets[so] {
				s.sockets[so] = true
				fresh = append(fresh, so)
			}
		}
		s.mu.Unlock()
		if len(fresh) > 0 {
			s.record("new-sockets", fresh)
			w.Invalidate()
		}
	}
}

// appsUseDarkTheme reads the Windows app theme; Gio has no API for it.
func appsUseDarkTheme() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}
