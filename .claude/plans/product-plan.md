---
round: 1
title: Torrent ohne Upload
---
# Torrent-Download ohne Upload
Problem: qBittorrent lädt immer mindestens 1 KiB/s an mindestens einen Peer hoch. Upload 0 bedeutet dort „unbegrenzt“.
Ziel: Du lädst Torrents herunter, ohne dass dein Rechner je Dateidaten an andere schickt.
Fertig, wenn:
- [ ] Ein Test-Torrent (Debian-ISO) lädt vollständig, Prüfsumme stimmt
- [ ] Ein Mitschnitt zeigt 0 Bytes Dateidaten von dir an andere
- [ ] Nach dem Download verlässt der Client den Schwarm sofort

```mermaid
sequenceDiagram
  participant C as Dein Client
  participant T as Tracker
  participant P as Andere Peers
  C->>T: Anmeldung, hochgeladen = 0
  T->>C: Liste der Peers
  C->>P: Handshake, „ich will Teile“
  C->>P: Teil 17 anfordern
  P->>C: Teil 17
  Note over C,P: Nie gesendet: eigene Teile, Freigabe, Dateidaten
  C->>T: fertig, abmelden
```

## Geändert seit Runde 0
- Neu: Fragen zu Bedienung, Magnet-Links und VPN
- Neu: Zielbild zeigt, was der Client sendet und was nie

## Entschieden
- Ansatz: eigener Client, der Upload-Code existiert gar nicht
- Problem, Ziel und Kriterien stimmen

## Was ich annehme
### Auf deinem Rechner ist noch kein VPN eingerichtet {#assume-novpn}
Geprüft: kein Netzwerkadapter von WireGuard, OpenVPN, Proton, Mullvad, Nord oder ähnlichen.

## Entscheidungen
### Wie bedienst du den Client? {#bedienung core}
- A · Befehl im Terminal | Magnet oder Datei als Argument | S
    mock: bar"PowerShell" line"leech magnet:?xt=…" line"ubuntu.iso  42 %  3,1 MB/s  18 Peers" line"Upload: 0 B"!
    + am schnellsten fertig, nichts läuft im Hintergrund
    - kein Überblick über mehrere Downloads
- B · Seite im Browser | Client läuft lokal, Bedienung unter localhost | M
    mock: bar"Downloads" input"Magnet-Link einfügen" btn"Hinzufügen" block"ubuntu.iso 42 %" line"Upload: 0 B"!
    + mehrere Downloads, Fortschritt, Löschen per Klick
    - ein Dienst muss laufen
- C · Eigenes Fenster | Desktop-App mit Liste | L
    mock: bar"Leech" col30[ line"Alle" line"Fertig" ] col[ block"ubuntu.iso 42 %" btn"Magnet hinzufügen" ]
    + wie qBittorrent, nur ohne Upload
    - doppelter Aufwand gegenüber B

### Du hast nur einen Magnet-Link. Wie findet der Client Peers? {#magnet core}
- A · Nur .torrent-Dateien | Magnet-Links gehen nicht | S
    flow: .torrent öffnen -> Tracker fragen -> Download
    + am einfachsten
    - viele Seiten bieten nur noch Magnet-Links
- B · Magnet mit Tracker | klappt, wenn der Link Tracker enthält | M
    flow: Magnet -> Tracker aus dem Link -> Metadaten von Peers! -> Download
    + deckt die meisten Magnet-Links ab
    - Links ohne Tracker scheitern
- C · Magnet mit Tracker und DHT | findet Peers auch ohne Tracker | L
    flow: Magnet -> Tracker oder DHT fragen! -> Metadaten von Peers! -> Download
    + funktioniert praktisch immer
    - DHT ist der aufwendigste Teil
    - dein Rechner beantwortet dann kleine DHT-Anfragen
Abwägung: DHT ist ein verteiltes Telefonbuch. Wer mitmacht, beantwortet Fragen nach anderen Peers (wenige Bytes, keine Dateidaten). Der Client würde sich dort nicht selbst als Quelle eintragen.

### Dein VPN fällt mitten im Download aus. Was passiert? {#vpn}
- [rec] A · Download stoppt sofort | läuft nur über das VPN | S
    flow: VPN weg -> Client stoppt! -> VPN wieder da -> läuft weiter
    + deine echte IP taucht nie im Schwarm auf
    Technik: Client bindet an den VPN-Adapter, ohne ihn keine Verbindung
- B · Läuft normal weiter | VPN ist optional | XS
    flow: VPN weg -> weiter über deine Leitung
    + kein Stillstand
    - deine echte IP ist dann sichtbar
- C · Ich nutze kein VPN | Client läuft immer direkt
Empfehlung A: Ein VPN nützt nur, wenn ein Ausfall nicht still auf deine echte Leitung umschaltet. Ein VPN-Anbieter muss P2P erlauben, das richtest du selbst ein.

## Voreinstellungen
Gilt, wenn du nicht widersprichst.
- Programmiersprache ist Go, Ergebnis ist eine einzelne .exe | Go 1.26 ist installiert {#sprache}
    Technik: Statt: Python 3.12, dann bräuchte jeder Start Python
- Downloads landen in Downloads\Leech | leicht wiederzufinden {#ordner}
- Abgebrochene Downloads laufen beim nächsten Start weiter | bereits geprüfte Teile bleiben {#resume}
- Höchstens 50 Peers pro Torrent | genug Tempo, schont den Router {#peers}
- Der Client meldet anderen nie, welche Teile er hat | dann fragt auch niemand danach {#stumm}
    Technik: kein bitfield, kein have, nie unchoke, kein piece, keine Metadaten an andere

## Blinde Flecken
### Downloads können deutlich langsamer sein als in qBittorrent {#risk-tempo impact=mittel}
Seeds liefern meist trotzdem, andere Downloader bevorzugen Peers, die etwas zurückgeben.

### Ein VPN macht geschützte Inhalte nicht legal {#risk-recht impact=hoch}
Es versteckt nur deine IP. Für Linux-ISOs und andere freie Inhalte ist alles in Ordnung.

## Plan-Skizze nach Freigabe
1. Grundgerüst in Go: .torrent lesen, Tracker fragen, Teile laden und prüfen
2. Je nach Wahl: Magnet-Links und DHT, VPN-Bindung, Bedienung
3. Test mit Debian-ISO: Prüfsumme und Mitschnitt der gesendeten Daten
