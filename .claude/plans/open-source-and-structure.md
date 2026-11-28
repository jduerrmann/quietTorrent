---
round: 2
title: Open Source und Aufbau
status: freigegeben
---
# Open Source, Oberfläche und Lizenz
Ziel: quietTorrent ist von Anfang an öffentlich, die Oberfläche lässt nichts am VPN vorbei, und die Regeln sind für ein öffentliches Repo aufgebaut.

Fertig, wenn:
- [x] Q-005 bis Q-009 sind beantwortet und als Decisions erfasst
- [x] Regeln liegen in `AGENTS.md`, die Voreinstellungen beider Runden sind umgesetzt
- [x] LICENSE und die öffentlichen Dateien liegen im Repo
- [ ] Regel 5 „Nur Go spricht mit dem Netz“ ist mit einem Test prüfbar (Paket 01 und 03)

| Was nach außen spricht | Vorher geplant | Jetzt |
|---|---|---|
| Go: Peers, Tracker, Web-Seeds, DNS | nur durch den VPN-Dialer | unverändert |
| Fenster-Technik | WebView2 erreicht Microsoft, auch ohne VPN | Gio, keine Browser-Engine |
| Prüfung | `go test` sieht nur den Go-Teil | Aufzeichnungs-Dialer plus Import-Prüfung sehen alles |

## Entschieden
- Öffentlich von Anfang an ([[public-from-the-start]])
- Der Fork ist ein öffentlicher GitHub-Fork, eingebunden per `replace` ([[fork-on-public-github]])
- Oberfläche mit Gio, ein Go-Prozess ohne Browser-Engine; Paket 01 ist der Spike ([[go-gio-stack]])
- Eigener Code unter GPL-3.0-only, der Fork bleibt MPL-2.0 ([[gpl-3-licence]])
- Name frei, Gio baut unter Windows ohne cgo (Installationsseite, v0.10.0 auf pkg.go.dev, Mirror am 23.11. aktualisiert)
- Voreinstellungen: Regeln in `AGENTS.md`, LF und `.editorconfig`, Test-first mit Testebenen und Spike-Ausnahme, `coder`-Agent, unabhängiges Review je Paket, `visual-plan` in `CLAUDE.md`, INDEX-Tabelle, Lizenz- und Lockfile-Regel, CI sobald ein Remote existiert, PRIVACY.md nennt jede Verbindung
- Barrierefreiheit: Gio hat unter Windows keine Screenreader-Brücke; Q-010 klärt, ob wir sie selbst bauen

## Plan-Schritte
1. Decisions, offene Fragen, Regeln, Standards und Plan-Map angepasst
2. README, LICENSE, CONTRIBUTING, SECURITY, PRIVACY, CHANGELOG, Vorlagen für Issues und PRs angelegt
3. Unabhängiges Review, Commit
4. Danach: GitHub-Repo und Fork anlegen (nach deinem OK), Paket 01
