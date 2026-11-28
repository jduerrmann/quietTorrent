---
round: 1
title: Regeln und Wissensbasis
---
# Regeln und Wissensbasis für quietTorrent
Problem: Das Projekt ist leer. Ein Agent wüsste nicht, dass der Client nie etwas hochladen darf, und auch nicht, wie du arbeitest.
Ziel: Regeln und Wissensbasis, zugeschnitten auf einen Client, der nur herunterlädt.
Fertig, wenn:
- [ ] `CLAUDE.md` und `AGENTS.md` verweisen auf eine gemeinsame `agent-rules.md`
- [ ] „Nie Upload“ steht als Invariante drin und ist durch einen Test abgesichert
- [ ] Die Wissensbasis hat INDEX, Entscheidungen und offene Fragen
- [ ] Die Entscheidungen aus der Produktplanung sind als Decisions erfasst

```mermaid
flowchart LR
  subgraph Einstieg
    C[CLAUDE.md]
    A[AGENTS.md]
  end
  subgraph kb [knowledge-base]
    R[agent-rules.md]
    E[engineering-standards.md]
    I[INDEX.md]
    D[decisions/]
    Q[open-questions.md]
    T[tech/]
    P[plans/]
  end
  C --> R
  A --> R
  R --> E
  R --> I
  I --> D
  I --> Q
  I --> T
  I --> P
```

## Entschieden
- Eigener Client, der nur herunterlädt, als eigenes Fenster („schlanke App“)
- Erst .torrent-Dateien, Magnet-Links später
- Ohne VPN keine Verbindung, Proton VPN möglichst eingebunden
- Go als einzelne .exe, Downloads in Downloads\Leech, Fortsetzen nach Abbruch, höchstens 50 Peers
- Der Client meldet nie, welche Teile er hat

## Was ich annehme
### Aufbau und Arbeitsweise folgen deiner üblichen Arbeitsweise {#assume-vorbild}
Das heißt: Regeln in `knowledge-base/agent-rules.md`, Chat auf Deutsch, Code und Wissensbasis auf Englisch, Commits nur nach deinem OK und ohne KI-Zeile, Obsidian-Vault, Pläne als kleine Pakete.

## Entscheidungen
### Wie entsteht das Fenster der App? {#gui core}
- A · Wails: Webseite im Fenster | Go plus HTML und TypeScript, WebView2 | M
    mock: bar"quietTorrent" block"ubuntu.iso 42 %  3,1 MB/s" block"debian.iso fertig" btn"Torrent öffnen"
    + freie Gestaltung mit HTML und CSS
    + WebView2 ist bei dir schon installiert
    - zweite Sprache und ein Frontend-Build
- B · Fyne: alles in Go | eigene Bedienelemente, eine Sprache | S
    mock: bar"quietTorrent" line"ubuntu.iso" block60 line"debian.iso" btn"Öffnen"
    + nur Go, ein Build, kleine Codebasis
    - sieht nicht nach Windows aus, Gestaltung begrenzt
- C · Echte Windows-Fenster | Win32-Steuerelemente aus Go | M
    mock: bar"quietTorrent" line"Name | Fortschritt | Tempo" line"ubuntu.iso | 42 % | 3,1 MB/s" btn"Hinzufügen"
    + winzige exe, sieht aus wie Windows
    - altbacken, jede Änderung an der Optik ist mühsam
Technik: Für Wails und C braucht es cgo nicht zwingend, für Fyne schon (gcc ist installiert).

### Wie viel vom Torrent-Protokoll schreiben wir selbst? {#protokoll core}
- A · Alles selbst | Tracker, Peers, Teile prüfen, später DHT | XL
    flow: eigener Code -> Peer-Protokoll ohne Upload! -> eigener Tracker-Code
    + der Upload-Code existiert nirgends, auch nicht in Bibliotheken
    - Monate statt Wochen, wenn DHT dazukommt
- B · Bibliothek mit Upload aus | fertige Go-Bibliothek, Upload abgeschaltet | S
    flow: anacrolix/torrent -> Einstellung NoUpload! -> fertig
    + Magnet, DHT und Tempo sofort da
    - Upload-Code ist da, nur abgeschaltet
    - meldet anderen weiterhin, welche Teile er hat
    Technik: Option `NoUpload` laut Doku, nicht nachgeprüft
- C · Peers selbst, Rest aus Bibliotheken | eigenes Peer-Protokoll, Tracker und DHT fertig | M
    flow: Bibliothek findet Peers -> eigenes Peer-Protokoll ohne Upload! -> Teile prüfen
    + Upload-Code fehlt genau dort, wo Daten fließen
    + DHT später ohne Eigenbau
    - Bibliotheken müssen zum eigenen Teil passen

### Woran erkennen wir, dass wirklich nichts hochgeht? {#absicherung}
- A · Nur Regel und Code-Review | S
- [rec] B · Test mit lokalem Seeder | ein Test-Seeder zählt jedes Byte vom Client | M
    flow: lokaler Seeder -> Client lädt Testdatei -> Seeder zählt: 0 Bytes Dateidaten!
    + läuft bei jedem `go test`
- C · Zusätzlich Mitschnitt vor jedem Release | Wireshark gegen einen echten Schwarm | L
    - Handarbeit, Wireshark fehlt bei dir noch
Empfehlung B: Der Test fällt bei jeder Änderung auf, nicht erst beim Release.

### In welcher Sprache zeigt die App ihre Texte? {#ui-sprache}
- [rec] A · Nur Deutsch | Texte an einer Stelle gesammelt | S
- B · Deutsch und Englisch | beide Sprachen von Anfang an | M
Empfehlung A: Ein privates Werkzeug. Gesammelte Texte lassen sich später übersetzen.

### Bekommt die App einen eigenen Look? {#look}
- [rec] A · Schlicht, eigener Name | ruhige Farben, hell und dunkel | S
- B · Fremdes Aussehen | Tokens und Wortmarke eines anderen Produkts | S
Empfehlung A: quietTorrent ist ein eigenes Produkt.

## Voreinstellungen
Gilt, wenn du nicht widersprichst.
- Arbeitstitel und Ordner heißen quietTorrent | lässt sich jetzt noch leicht ändern {#name}
- Kein Netzzugriff ohne Klick | keine Telemetrie, kein Update-Check {#local}
- Prüfungen sind gofmt, go vet, staticcheck und go test | staticcheck installiere ich {#checks}
- Test zuerst für Protokoll, Prüfsummen und Fortsetzen | dort sitzen die Fehler {#testfirst}
- Ein Advisor-Subagent prüft schwer umkehrbare Entscheidungen | zweite Meinung vor Festlegungen {#advisor}
    Technik: Modell `claude-fable-5-2`, nur lesend
- Downloads und .torrent-Dateien kommen nie ins Repository | nur ein freier Test-Torrent {#gitignore}

## Plan-Skizze nach Freigabe
1. Regeln, Standards und Wissensbasis anlegen, `.claude/settings.json` mit Rückfrage vor Commit und Push
2. Decisions aus der Produktplanung und dieser Runde schreiben
3. Offene Fragen erfassen: Tempo ohne Upload, Proton-VPN-Einbindung, Magnet und DHT
4. Commit vorschlagen
