---
round: 1
title: Paket 04 Patch-Set
---
# Paket 04: Patch-Set im Fork
Problem: Der Fork sendet mehr als erlaubt und bleibt nach dem Download im Schwarm.
Ziel: Der Fork sendet nur, was die Allowlist erlaubt, und verlässt den Schwarm von selbst, belegt durch den Seeder-Test.
Fertig, wenn:
- [ ] Alle Fälle des Seeder-Tests grün, ohne Build-Tag
- [ ] Jeder Patch steht mit seinem Testfall in tech-fork-patches
- [ ] Ein Frame außerhalb der Allowlist schließt die Verbindung, nachgewiesen im Test

| Regel | Heute | Nach Paket 04 |
|---|---|---|
| Stück-Meldungen (have, bitfield) | werden gesendet | nie |
| Erweiterungs-Handshake | 6 Schlüssel, Holepunch angeboten | nur m mit ut_metadata |
| Metadaten an fremde Peers | werden gesendet | nie, Anfrage ignoriert |
| Holepunch | leitet weiter, wählt Adressen | aus |
| Download fertig | bleibt verbunden, kein stopped | stopped, Verbindungen zu, Stille |
| Peer-ID und User-Agent | upstream-Kennung | eigene Kennung |
| Unbekannter Frame | geht raus | Verbindung wird geschlossen |

bars: Seeder-Test heute rot 12 | heute grün 10 | Ziel rot 0!

## Entscheidungen

### Wo sitzt die Sicherung, die jeden ausgehenden Frame prüft? {#allowlist core}
Die Quellen werden in jedem Fall im Fork abgestellt. Die Sicherung fängt, was dabei übersehen wird.
| Kriterium | A · Filter in unserem Code | B · Prüfung im Fork | C · Beides |
|---|---|---|---|
| Eine Stelle deckt alles ab | + | - | + |
| Übersteht Upstream-Updates ohne Konflikt | + | - | o |
| Kennt die Bedeutung der Nachricht | o | + | + |
| Wenig Code | + | o | - |
- A · Filter in unserem Code | eine Hülle um jede Peer-Verbindung | M
    flow: Fork schreibt Bytes -> unser Filter liest mit! -> erlaubt, sonst Verbindung zu? -> Netz
    - zweiter Parser für das Wire-Format
    Technik: reiner Parser ohne net, aufgerufen aus dem Write des VPN-Dialers; hält Bytes, bis ein Frame geprüft ist; teilt keinen Code mit dem Parser des Tests
- B · Prüfung im Fork | an den vier Schreibstellen | M
    flow: Fork baut Nachricht -> Prüfung an 4 Stellen! -> erlaubt, sonst Verbindung zu? -> Netz
    - ein Update kann eine fünfte Stelle schaffen
    Technik: writeToBuffer verwirft heute Fehler, braucht also zusätzlich einen Patch zum Schließen
- C · Beides | doppelte Sicherung | L
    flow: Fork prüft! -> unser Filter prüft! -> Netz
    + ein Fehler in einer Schicht reicht nicht für ein Leck
    - doppelte Pflege, doppelte Tests
Abwägung: Der Advisor wählt A: die einzige Stelle, die alle vier Byte-Pfade sieht, schließen kann und beim Rebase unberührt bleibt. A und C ändern Bedingung 1 der Fork-Entscheidung und den Wortlaut von §4.

### Ein Download ist fertig. Wer verlässt den Schwarm? {#leave}
- [rec] A · Unser Code | entfernt den fertigen Torrent | S
    flow: alle Stücke geprüft -> unser Code entfernt Torrent! -> stopped an Tracker -> Verbindungen zu
    + kein Patch nötig
    Technik: Complete() beobachten, Drop(), Handle behalten (der Announcer hält den Torrent nur schwach); ein Test prüft, dass ein Wählversuch, der beim Fertigwerden noch läuft, nichts mehr sendet
- B · Patch im Fork | M
    flow: alle Stücke geprüft -> Fork sendet stopped! -> Verbindungen zu
Empfehlung A: Upstream sendet stopped für entfernte Torrents. Zeigt der Test eine Lücke, kommt ein kleiner Patch dazu.

### Meldet quietTorrent dem Tracker vor stopped noch „fertig“? {#completed}
flow: letztes Stück geprüft -> completed? -> stopped -> Stille
- [rec] A · Nein, nur stopped | eine Meldung, dann Stille | XS
    Technik: das completed-Ereignis im Announcer unterdrücken
- B · Ja, completed und stopped | wie upstream
    - Tracker führt uns kurz als Seeder
Empfehlung A: Ein Seeder sind wir nie.

### Der Tracker meldet einen IPv6-Peer, das VPN hat kein IPv6. Was passiert? {#ipv6}
- [rec] A · VPN-Dialer lehnt ab | kein Socket, kein Paket | XS
    flow: IPv6-Adresse vom Tracker -> Fork will wählen -> unser Dialer lehnt ab! -> kein Paket
    - Testfall wird gelockert: abgelehnt, kein Socket
- B · Fork verwirft die Adresse | kein Wählversuch | S
    flow: IPv6-Adresse vom Tracker -> Fork verwirft! -> ~Wählversuch~
    - Einstellung ist fest, folgt dem VPN nicht
Empfehlung A: Der Dialer ist ohnehin die eigentliche Sperre, und der IPv6-Zustand des VPN kann wechseln.

### Ein Torrent nennt nur einen HTTPS-Tracker. Was passiert? {#https}
- [rec] A · Go prüft alle Zertifikate selbst | eingebaute Stammzertifikate, kein Patch | S
    flow: HTTPS-Tracker -> Go prüft gegen eingebaute Wurzeln! -> Announce durchs VPN
    + gilt für den ganzen Prozess
    - Zertifikate altern mit dem Release
    Technik: godebug x509usefallbackroots=1 in go.mod plus golang.org/x/crypto/x509roots/fallback (Lizenz vorher prüfen)
- B · Patch nur im HTTP-Tracker | S
    - andere HTTPS-Stellen bleiben bei Windows
- C · MVP lehnt HTTPS-Tracker ab | XS
    - manche Torrents laden dann gar nicht
Empfehlung A: Windows kann bei der Prüfung selbst nachladen, außerhalb unseres Dialers.

### Welche Kennung zeigt quietTorrent anderen Peers? {#peerid}
- [rec] A · -QU0010- | großes Q, U von quiet
- B · -qT0010- | kleines q wie bei qBittorrent
Beleg: QT ist schon vergeben (Qt-4-Beispielclient), qB ist qBittorrent. Vor dem Festlegen prüfe ich die Kennung gegen die bekannten Listen.
Empfehlung A: Ein kleines q sieht nach Verwandtschaft mit qBittorrent aus.

### Abgeschaltete Netzwerk-Pfade im Fork: entfernen oder als Ausnahme führen? {#symbols}
flow: Symbolprüfung findet 13 Stellen -> fehlender Hook: Fehler! -> Rest: abgeschaltet, benannte Ausnahme
- [rec] A · Fehler statt Fallback, Rest Ausnahme | S
    + Socket-Liste des Prozesses fängt jede Nutzung
    Technik: Patch in tracker/udp/socket.go und eine Prüfung in checkConfig; Ausnahmen mit erwarteter Anzahl je Datei
- B · Alles entfernen | L
    - viele Rebase-Konflikte bei jedem Update
Empfehlung A: Die Konfiguration schaltet die Pfade an einer Stelle ab, und zwei Tests fangen jede Nutzung.

## Voreinstellungen
Gilt, wenn du nicht widersprichst.
- Fork-Klon unter C:\Projects\torrent, Branch quiettorrent auf v1.63.0 {#clone}
    Technik: lokal per go.work (nicht eingecheckt); go.mod zeigt erst am Ende auf den neuen Fork-Stand
- Push in den Fork erst nach deinem OK {#push}
- User-Agent lautet quietTorrent/0.1.0 {#ua}
- Client-Konfiguration liegt in einem eigenen Paket für Test und Engine {#cfgpkg}
    Technik: ersetzt newClientConfig im Seeder-Test; Paket 06 baut darauf auf
- WebTorrent-Code bleibt gelinkt, aber abgeschaltet {#pion}
    Technik: Statt: pion aus dem Fork entfernen, großer Patch

## Blinde Flecken
### Ein übersehener Quellpfad schließt Verbindungen im echten Schwarm {#risk-close impact=mittel}
Kein Leck, aber der Download stockt. Das Log nennt den Typ.

## Plan-Skizze nach Freigabe
1. Fork klonen, Branch anlegen, go.work einrichten
2. Patches: have, bitfield, Erweiterungs-Handshake, Metadaten, Holepunch, Hook-Fallbacks
3. Sicherung nach deiner Wahl, Test mit einem verbotenen Frame
4. Eigene Konfiguration, Zertifikate, Verlassen des Schwarms, Build-Tag weg
5. tech-fork-patches, Standards §4–5, Review, Commit-Vorschlag
