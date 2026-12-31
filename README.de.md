# Hostower

[简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | [English](README.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | [Français](README.fr.md) | **Deutsch**

**Ein selbst gehosteter Kontrollturm für Ihre Server.** Eine Person sieht alle ihre Hosts an einem Ort und kann auf ihnen handeln. Jede Änderung durchläuft eine deterministische Risikoprüfung und eine Genehmigung durch einen Menschen und hinterlässt einen überprüfbaren Audit-Nachweis.

![Agent-Zusammenarbeit: Der Turm verteilt Aufgaben an KI-Coding-Assistenten auf mehreren Hosts](docs/images/screenshots/en/crew.gif)

KI-Coding-Assistenten auf Ihren Hosts folgen denselben Regeln: Jede Aufgabe wird nach Risiko eingestuft, von einem Menschen genehmigt und auditiert.

Der Name setzt sich aus host + tower zusammen: Ein Leuchtturm sieht jedes Schiff auf dem Wasser und weist ihm den Weg.

Aktuelle Version: **v0.53.10** (siehe [CHANGELOG.en.md](CHANGELOG.en.md)). Solange keine externe Sicherheitsprüfung abgeschlossen ist, betreiben Sie Hostower in einem privaten Netzwerk oder hinter einem Reverse-Proxy, der Benutzer authentifiziert.

Hostower ist für eine einzelne Person gedacht: Es gibt genau ein Konto (den Eigentümer), keine weiteren Mitglieder und keine Berechtigungsstufen. Teilen Sie dieses Konto nicht, denn wer angemeldet ist, kann auf allen Hosts handeln.

## So funktioniert es

Jeder Vorgang – ob aus der Weboberfläche, der Kommandozeile, dem Chatbot oder einem MCP-Client – nimmt denselben Weg:

```
entry → gateway (authentication, origin check, rate limit) → security kernel: classify → approve → execute → audit → executor → host
```

| Stufe | Bedeutung | Beispiele | Behandlung |
| --- | --- | --- | --- |
| L0 | Nur lesen | `df -h`, `docker ps` | Wird automatisch ausgeführt |
| L1 | Änderung | Pakete installieren, Konfiguration bearbeiten, Dienste neu starten | Eine Genehmigung |
| L2 | Hohes Risiko | Daten löschen, Firewall oder sshd ändern, neu starten | Genehmigung in der Weboberfläche mit einem an Ort und Stelle bestätigten Passkey oder Authenticator-Code, dazu Eingabe des Hostnamens |
| L3 | Am gefährlichsten | `rm -rf /`, Schreiben auf Blockgeräte, Lesen privater Schlüssel, `curl … \| sh` | Nur der Eigentümer kann freigeben, nach Bestätigung auf der Webseite und Eintippen der Bestätigung; das Lesen solcher Dateien wird weiterhin sofort abgelehnt |

Der Eigentümer kann Hosts einen Freigabemodus geben, damit von KI-Assistenten (über den MCP-Zugang) eingereichte Anfragen seltener auf einen Menschen warten: Bei „Automatisch“ läuft das L1 der KI direkt, bei „Vollzugriff“ laufen L1 und L2 direkt. L3 und Anfragen von Menschen sind nicht betroffen, und so ausgeführte Anfragen werden im Audit-Log als „Freigabe per Richtlinie“ vermerkt. Neue Hosts stehen standardmäßig auf „Freigabe“.

Selbst auf der Seite eingereichte Vorgänge führen nicht mehr zur Anfrageseite: L1 läuft direkt nach dem Einreichen (in den Einstellungen abschaltbar), L2 öffnet an Ort und Stelle einen Bestätigungsdialog und läuft, sobald Sie den Hostnamen eingeben und Ihre Identität bestätigen. Der Genehmigende wird wie gewohnt im Audit vermerkt.

Unter **Apps → Installiert** kann der Eigentümer automatisch angeforderte Updates gesammelt genehmigen. Nach einer Identitätsprüfung kann er auch automatische L2-Updates für eine bestimmte App-Instanz auf einem Host erlauben. Diese Berechtigung ist standardmäßig deaktiviert. L3-Anfragen müssen einzeln genehmigt werden.

Die Stufe vergibt eine Regel-Engine: Ein Shell-Parser zerlegt Pipes, `&&`, Befehlsersetzungen und `sh -c` in einzelne Befehle, prüft jeden davon und nimmt die höchste Stufe. Befehle, die sich nicht parsen lassen oder unbekannt sind, gelten als L1. Das Verhalten der Engine ist durch eine [Testtabelle](internal/kernel/risk/testdata/table.txt) festgelegt.

## Funktionen

| Bereich | Was Sie bekommen |
| --- | --- |
| Hosts | Verwaltung über SSH, ohne etwas auf dem Host zu installieren; ein eingebauter lokaler Host (beim direkten Ausführen des Binärprogramms oder mit dem Host-Modus-Image); Hosts in der Oberfläche hinzufügen, bearbeiten, löschen und neu verbinden |
| Überwachung | Eine dauerhafte SSH-Verbindung pro Host, die alle 5 Sekunden eine Messung streamt: CPU, Speicher, Last, Datenträger-I/O, Netzwerk, Dateisystembelegung, Temperatur, Auslastung pro Container; Verlauf auf der Festplatte mit einstellbarer Aufbewahrungsdauer; ein optionaler erweiterter Collector ergänzt eine Prozessrangliste |
| Betrieb | Befehle mit gestreamter Ausgabe ausführen; Stapel, schrittweise Ausführung (rolling), Probeläufe, Abbruch bei Fehler; parametrisierte Snippets; ein interaktives Terminal (als L2 genehmigt, vollständig aufgezeichnet, mit Wiedergabe); Dateien durchsuchen, suchen, ansehen, bearbeiten, hochladen und herunterladen; Dateien auf mehrere Hosts verteilen und Dateien nach Namensmuster von mehreren Hosts einsammeln |
| Pflege | Status und Steuerung von systemd-Diensten; Speicherbelegung nach Verzeichnis mit sicherem Aufräumen; Sicherheitscheck; Docker-Volumes; Anbieter, Ablaufdatum und monatliche Kosten jedes Hosts; App-Sicherungen, die sich auf einen anderen Host kopieren lassen, und eine tägliche automatische Sicherung des Panels selbst; geplante Aufgaben mit Ausführungsverlauf |
| Container und Apps | Container und Images verwalten, per Image bereitstellen oder aktualisieren, bei Registries anmelden; ein App-Katalog (Docker-Compose-Apps und npm-CLI-Tools, darunter OpenList, LiteLLM, Open WebUI und Ollama), der nach der Installation Zugriffsadresse, anfängliches Konto und erste Schritte nennt; geplante Sicherung und Wiederherstellung der App-Daten; für jeden Host prüfen, welchen Typ und Risikowert die Ausgangs-IP hat (IPv4 und IPv6 getrennt), welcher Region ihn die KI-Dienste zuordnen und welche Signale ihrer Risikoprüfung es gibt, ob er Modell-APIs wie OpenAI, Claude und Gemini nutzen kann, ob sich Websites wie Google, YouTube und Netflix öffnen lassen und in welcher Region, und welche KI-CLI-Tools installiert sind; Docker über die Oberfläche auf Hosts installieren, denen es fehlt. Unter **Apps → Installiert** kannst du in langen Menüs nach oben und unten scrollen. Auf breiten Bildschirmen entfallen im Menü die Aktionen, die bereits in der Zeile stehen. |
| Netzwerk | Firewall (ufw / firewalld, ohne sich auszusperren); Caddy- oder Nginx-Sites (Reverse-Proxy, statisches Verzeichnis, Weiterleitung, automatisches HTTPS) mit Installation, Deinstallation und Anleitung; Zertifikatserneuerung; Fail2ban; Tailscale und WireGuard installieren, vernetzen und deinstallieren, zwei Hosts in einem Schritt verbinden, testen, ob IPv4 oder IPv6 die bessere Leitung ist, und einen Host danach über den Tunnel verbinden |
| KI-Assistenten | Claude Code, Codex CLI, Antigravity CLI, OpenClaw oder Hermes Agent auf Ihren Hosts wie im Chat Arbeit übergeben und auf ihre Antworten eingehen; Modell und Denkaufwand wählen und erzeugte Bilder und Dokumente direkt im Chat ansehen; bei jeder Antwort Gedankengang und verwendete Werkzeuge aufklappen; dieselbe Aufgabe an mehrere geben, die Antworten nebeneinander vergleichen und dann einen davon zusammenfassen lassen; die Kollaborationskarte zeigt live die ausgehenden Vorgänge, welche Assistenten gerade nachdenken und die Modellaufrufe über ein Gateway; in einem Hermes mehrere Bots mit eigenem Namen, Charakter und Aufgabenbereich anlegen und einzeln mit ihnen chatten oder den Haupt-Agent ihnen Arbeit geben lassen |
| Langzeitgedächtnis | Legen Sie für jede Person eine Hindsight-Identität an. Ihre Hermes-Instanzen teilen sich Erinnerungen und Schlüssel. Im Panel können Sie die abgerufene Menge pro Instanz einstellen und Schlüssel wechseln. Verbinden Sie Hosts über WireGuard oder Tailscale. |
| Offline-Downloads | qBittorrent 5.3.2 und Lumibox 0.7.0 auf demselben Host teilen sich nur den Downloadordner. Datenbank und Schlüssel von Lumibox bleiben getrennt. Mit Aleph 0.19.0 können Sie über Prowlarr suchen und ausgewählte Treffer an Lumibox übergeben. |
| Prowlarr gemeinsam nutzen | Verbinden Sie bis zu 16 Aleph-Instanzen mit einer Prowlarr-Instanz. Suchen Sie nach Hostname, Alias oder Containername. Lokal behält jedes Aleph sein eigenes Netzwerk. Hostübergreifend nutzen Sie einen gemeinsamen Tunnel oder binden Prowlarr hinter einem HTTPS-Reverse-Proxy nur an die Loopback-Adresse. |
| Ressourcensuche | Verbinden Sie den Standardassistenten oder ein bestimmtes Hermes-Profil im Container mit einer kompatiblen Aleph-Instanz. Vergeben Sie für jeden Assistenten eigene Rechte für die Suche, das Speichern nach Bestätigung oder das automatische Speichern. Für die reine Prowlarr-Suche gibt es einen eigenständigen Adapter mit Lesezugriff. |
| MCP-Zugang | KI-Assistenten wie Claude Code, Codex, OpenClaw und Hermes Agent verbinden sich per MCP mit einem vom Eigentümer ausgestellten Token, um Hosts aufzulisten, Metriken zu lesen, Risikostufen abzuschätzen, Befehle einzureichen und Ergebnisse abzurufen; Anfragen werden wie gewohnt eingestuft, L1 und L2 genehmigt ein Mensch auf der Webseite, die KI kann nie genehmigen |
| Zugangsdaten | SSH-Zugangsdaten, Registry-Anmeldungen und App-Geheimnisse zentral mit Envelope-Verschlüsselung gespeichert; überall sonst erscheint nur `ref:<name>` |
| Audit | Hash-Kette, Datenbank-Trigger gegen Manipulation, eine JSONL-Dateikopie, Offline-Prüfung; optional Archivieren und anschließendes Bereinigen |
| Anmeldung | Passkeys, Passwörter (optional mit Authenticator-Codes), OIDC-Single-Sign-On; L2-Genehmigungen erfordern eine erneute Bestätigung an Ort und Stelle; einheitliche Anmeldung für Ihre Apps mit Authelia aus dem App-Katalog: Apps mit OIDC melden sich darüber an, und jede HTTPS-Seite kann eine Anmeldung verlangen, wobei Pfade wie Abo-Links offen bleiben können |
| Benachrichtigungen und Chat | Push auf Handy und Browser, Telegram, Feishu/Lark, Discord, E-Mail; Meldungen für Hosts offline, Traffic, Festplatte, Speicher, CPU, nicht erreichbare Websites, ablaufende Zertifikate und Hosts sowie ungewohnte Anmeldungen, mit einstellbaren Warnschwellen, Ruhezeiten und Wartungsfenstern; Telegram-Direktnachrichtenbefehle (Status, Einreichen, Notfallpause – niemals Genehmigen) |
| Geschwindigkeitstest | Latenz, Download und Upload, mit optionalen Traceroutes, die die Carrier-Route abschätzen (China Telecom CN2 GIA/GT, China Unicom 9929/4837, China Mobile CMIN2/CMI) |
| Bereitstellung | Ein einzelnes statisches Binärprogramm; ein Standard-Image und ein Host-Modus-Image; signierte Selbstaktualisierung |
| Oberfläche | Vereinfachtes Chinesisch, traditionelles Chinesisch, Englisch, Japanisch, Koreanisch, Französisch, Deutsch; helles und dunkles Design |

## Screenshots

Aufnahmen aus dem Entwicklungsmodus (simulierte Hosts), Oberfläche auf Englisch.

| **Übersicht: alle Hosts auf einen Blick** | **Host-Details: Live-Metriken** |
| --- | --- |
| ![Übersicht: alle Hosts auf einen Blick](docs/images/screenshots/en/overview.png) | ![Host-Details: Live-Metriken](docs/images/screenshots/en/host.png) |
| **Ausführen: Risikovorschau vor dem Absenden** | **Genehmigung: an den exakten Befehl gebunden** |
| ![Ausführen: Risikovorschau vor dem Absenden](docs/images/screenshots/en/run.png) | ![Genehmigung: an den exakten Befehl gebunden](docs/images/screenshots/en/request.png) |
| **Sicherheitscheck: was zu beheben ist und wie** | **Systemdienste: Status, Protokolle und Neustart** |
| ![Sicherheitscheck: was zu beheben ist und wie](docs/images/screenshots/en/checkup.png) | ![Systemdienste: Status, Protokolle und Neustart](docs/images/screenshots/en/services.png) |
| **Container: Auslastung und Update-Hinweise** | **App-Katalog** |
| ![Container: Auslastung und Update-Hinweise](docs/images/screenshots/en/containers.png) | ![App-Katalog](docs/images/screenshots/en/apps.png) |
| **Audit: eine überprüfbare Hash-Kette** | **Assistenten Arbeit wie im Chat übergeben** |
| ![Audit: eine überprüfbare Hash-Kette](docs/images/screenshots/en/audit.png) | ![Assistenten Arbeit wie im Chat übergeben](docs/images/screenshots/en/agents.png) |
| **Umgebungsprüfung: Ausgangs-IP, Region und Risikoprüfung der KI-Dienste** | **Dateisynchronisierung: auf mehrere Hosts verteilen, von mehreren Hosts einsammeln** |
| ![Umgebungsprüfung: Ausgangs-IP, Region und Risikoprüfung der KI-Dienste](docs/images/screenshots/en/env.png) | ![Dateisynchronisierung: auf mehrere Hosts verteilen, von mehreren Hosts einsammeln](docs/images/screenshots/en/sync.png) |
| **Mehrere Hermes-Instanzen mit einer Person verbinden** | **Einen Hermes-Assistenten mit Aleph-Ressourcen verbinden** |
| ![Mehrere Hermes-Instanzen mit einer Person verbinden](docs/images/screenshots/en/hindsight.png) | ![Einen Hermes-Assistenten mit Aleph-Ressourcen verbinden](docs/images/screenshots/en/aleph-resources.png) |

**Aleph und Hermes nach Host auswählen** · [Anleitung zur Einrichtung](docs/faq.de.md)

Speichern und testen Sie URL und API-Schlüssel von Prowlarr in jeder Aleph-Instanz. Alle Nutzer derselben Prowlarr-Instanz teilen sich Indexer, Schlüssel und Suchverlauf. Für eine Trennung richten Sie separate Prowlarr-Instanzen ein.

Verwende Aleph v0.35.0 und die Hermes-Containervorlage `1.1.1-6`. Wähle unter **Apps → Installiert** bei Aleph **Hermes verbinden** oder bei Hermes **Aleph verbinden**. Wähle die Gegenstelle nach Host aus, prüfe den Namen des API-Schlüssels und reiche den Plan ein. Auf der Detailseite der L3-Anfrage gibt der Eigentümer den Bestätigungstext ein und bestätigt seine Identität einmal per Passkey oder Einmalcode. Hostower erstellt beide Container neu und prüft die Verbindung in beide Richtungen. Auf demselben Host kannst du die **vertrauenswürdige Aleph-Adresse** leer lassen.

Lege anschließend in Aleph unter **Download-Suche → Assistentenzugriff** die Rechte für jeden Assistenten fest. Entziehe diese Rechte, bevor du die Verbindung trennst. Manuelle HTTPS-Einstellungen bleiben erhalten. Mit einem Hostower-Chat-Token zeigt Aleph unter **Direkt mit Hermes verbunden** die Avatare der Assistenten an, die der verknüpften Instanz zugeordnet sind.

Unter **Einstellungen → Fähigkeiten → Ressourcen finden und speichern** in Aleph kannst du die Fähigkeit für eine bestimmte Hermes-Instanz und einen Assistenten installieren, aktualisieren oder entfernen. Sie liefert nur Anweisungen. Zugriff erteilst du separat. Wenn eine Bestätigung nötig ist, erscheinen zuordenbare Speicheranfragen im ursprünglichen Chat, auch nach einer Delegation. Du kannst sie auch unter **Downloads** prüfen.

Wenn ein Assistent mehrere Aleph-Suchergebnisse zusammenfasst, bittet Hostower ihn, sie in einer Tabelle zu vergleichen. Das gilt auch für Treffer anderer Assistenten. Wische im Chat seitlich über breite Tabellen, um die übrigen Spalten zu sehen.

Öffne im Aleph-Chat **Suchergebnisse dieser Runde** und wähle einen Treffer aus, um den Zielordner ohne erneute Suche zu prüfen. Der Download startet erst nach deiner Bestätigung. Bei abgelaufenen Treffern oder unklarer Herkunft kannst du die Suche über die Antworttabelle wiederholen.

Wenn ein Assistent von sich aus nachfragen soll, chatte zuerst mit ihm und öffne dann **Eigenständige Nachrichten** im Chatmenü von Aleph. Die Funktion ist für jeden Assistenten zunächst ausgeschaltet. Themen, Prüfintervall, Tageslimit und Ruhezeiten kannst du einzeln festlegen. Aktualisiere bei einer direkten Verbindung das Hermes-Plugin `aleph-link`. Mit einem Hostower-Chat-Token muss der verwaltete Hermes-Container auf einem Host laufen, der L1-Aktionen ohne manuelle Freigabe erlaubt. Hosts mit hoher Sensibilität sind ausgeschlossen. Auch Prüfungen ohne anschließende Nachricht können Modellkontingent verbrauchen.

![Hermes-Instanz auf demselben oder einem anderen Host auswählen](docs/images/screenshots/en/assistant-binding.png)

**Kopplung über Hostower**

Hinterlegen Sie in Aleph ab v0.15.0 ein Hostower-Chat-Token. Unter **Download-Suche → Assistentenzugriff → Zugriff gewähren** können Sie einen Hermes-Assistenten auswählen oder anlegen. Lassen Sie Pop-ups zu. Der Hostower-Eigentümer bestätigt die Aleph-Adresse, den Assistenten und die Berechtigungen, bevor Aleph den Schlüssel ausstellt. Anschließend gibt er die Verbindungsanfrage frei.

<p align="center"><img src="docs/images/screenshots/en/pairing.png" alt="Quelle, Instanz und Berechtigungen prüfen" width="390" /></p>

Für die manuelle Einrichtung öffnen Sie unter **Apps → Installiert** die **Ressourcenverbindungen** von Prowlarr. Wählen Sie zuerst Aleph und dann Hermes aus. Geben Sie Hermes nur den Schlüssel, den Aleph für diesen Assistenten ausgestellt hat. Auf einem anderen Host muss Hermes Aleph über HTTPS erreichen können. Fügen Sie bei manueller Eingabe `/agent-resources` an die URL an.

![Aleph und Hermes nach Host auswählen](docs/images/screenshots/en/prowlarr.png)

## Mit Hermes suchen und speichern

Wähle pro Assistent einen Weg. Auf demselben Host dient ein eigenes Docker-Netz zur Verbindung. Für die beidseitige Verbindung zwischen Hosts nutzt Hostower bevorzugt einen gemeinsamen WireGuard- oder Tailscale-Tunnel. HTTPS ist ebenfalls möglich. Für die reine Suche installierst du den Adapter auf dem Prowlarr-Host. Für Downloads verbindest du die Aleph-Vollversion mit Speicherrecht.

```mermaid
flowchart TB
    M("Hostower · Installation und Freigaben") -.-> R("Eigenständiger Suchadapter")
    M -.-> H("Mehrere Hermes-Instanzen auf mehreren Hosts")
    U("Benutzer") --> H
    U --> A("Aleph-Vollversion")
    M -.-> A
    A -->|"Chat-API"| H
    H -->|"Nur Suche · MCP"| R
    H -->|"Beschränktes MCP"| A
    R -->|"Suche"| P("Prowlarr")
    A -->|"Suche"| P
    A -->|"Download in freigegebenen Ordner"| L("Lumibox")
    classDef lookup fill:#e6f6f1,stroke:#399985,color:#134e48
    classDef save fill:#eaf1ff,stroke:#5077bf,color:#1b417d
    class R,P lookup
    class A,L save
```

Pro Adapter sind bis zu 32 Berechtigungen möglich. Der Entzug einer Berechtigung unterbricht die Suche der anderen Assistenten nicht. Alle teilen sich die Prowlarr-Indexer, den Suchverlauf und das Abfragekontingent. [Einrichtungsanleitung](docs/faq.de.md#eigenständiger-suchadapter)

![Suchzugriff für Hermes-Assistenten auf verschiedenen Hosts mit dem eigenständigen Adapter einrichten](docs/images/screenshots/en/search-adapter.png)

## Schnellstart

Auf einem Linux-Server mit Docker und Docker Compose v2 als root (oder mit einem sudo-Konto) ausführen:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh)
```

Für eine bestimmte Version hängen Sie deren Tag an (zum Beispiel `v0.53.10`):

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh) v0.53.10
```

Für das Host-Modus-Image (verwaltet auch die eigene Maschine, läuft privilegiert) fügen Sie `--host` hinzu:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh) --host
```

Für den Zugriff per HTTPS über eine Domain geben Sie die öffentliche Adresse mit `--url` an. Ist es `https://` plus Domain, installiert das Skript zusätzlich Caddy auf dem Rechner, leitet die Domain per Reverse Proxy an das Panel weiter und besorgt ein Zertifikat – danach öffnen Sie direkt diese Adresse (die Domain muss bereits auf den Rechner zeigen, und die Ports 80 und 443 müssen erreichbar sein). Belegt schon ein anderes Programm wie Nginx Port 80 oder 443, lässt das Skript es unangetastet und zeigt, wie Sie es anbinden; mit `--no-proxy` wird Caddy nicht installiert. Die Caddy-Site ist genauso geschrieben wie unter **Sites** im Tab **Netzwerk** des Hosts hinzugefügte Sites und lässt sich dort später ändern:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh) --url https://hostower.example.com
```

Das Skript installiert nach `/opt/hostower` (änderbar mit `--dir`), lädt die Compose-Datei der gewählten Version, startet den Container und gibt URL, den Benutzernamen `admin` und das Initialpasswort aus. Ein erneuter Aufruf aktualisiert an Ort und Stelle und behält `data/`. Es lauscht nur auf `127.0.0.1`; SSH-Tunnel, HTTPS und Sicherungen siehe [Mit Docker bereitstellen](#mit-docker-bereitstellen).

Lieber das Skript lesen, bevor es als root läuft? Laden Sie es zuerst herunter:

```bash
curl -fsSLO https://raw.githubusercontent.com/tsienwan/hostower/main/install.sh
less install.sh
bash install.sh
```

## Mit Docker bereitstellen

Offizielle Images werden in der GitHub Container Registry für linux/amd64 und linux/arm64 veröffentlicht:

| Image | Verwendung |
| --- | --- |
| `ghcr.io/tsienwan/hostower:0.53.10` | Standard-Image: ohne root, schreibgeschütztes Root-Dateisystem, keine Shell. Verwaltet Hosts per SSH (auch die eigene Maschine, als gewöhnlicher SSH-Host hinzugefügt). Empfohlen. |
| `ghcr.io/tsienwan/hostower:0.53.10-host` | Host-Modus-Image: verwaltet zusätzlich die eigene Maschine als eingebauten Host `local`. Läuft privilegiert – Befehle auf dieser Maschine laufen als root. |

`0` und `latest` (bzw. `0-host` und `latest-host`) zeigen immer auf die neueste Version; legen Sie in Produktion eine genaue Version wie `0.53.10` fest.

### 1. Starten

```bash
mkdir -p ~/hostower && cd ~/hostower
curl -fsSLO https://raw.githubusercontent.com/tsienwan/hostower/main/deploy/compose.yaml
mkdir -p data config
sudo chown 65532:65532 data        # das Standard-Image läuft mit UID 65532 und muss in data/ schreiben können
docker compose up -d
```

Für das Host-Modus-Image verwenden Sie stattdessen `compose.host.yaml` (es läuft als root, `chown` ist nicht nötig):

```bash
curl -fsSLO https://raw.githubusercontent.com/tsienwan/hostower/main/deploy/compose.host.yaml
mkdir -p data config
docker compose -f compose.host.yaml up -d
```

### 2. Erste Anmeldung

```bash
sudo cat data/initial-password
```

Melden Sie sich mit diesem Passwort als `admin` unter <http://localhost:8693> an. Ändern Sie danach unter **Einstellungen → Sicherheit** das Passwort und fügen Sie einen Passkey oder Authenticator hinzu. Die Compose-Dateien lauschen nur auf `127.0.0.1`; auf einem entfernten Server öffnen Sie zuerst einen SSH-Tunnel und rufen dieselbe Adresse auf Ihrem Rechner auf:

```bash
ssh -L 8693:127.0.0.1:8693 user@your-server
```

### 3. Über HTTPS bereitstellen

Stellen Sie Hostower hinter einen Reverse Proxy, der TLS terminiert. Setzen Sie in `compose.yaml` `HOSTOWER_PUBLIC_URL` auf die öffentliche Adresse (zum Beispiel `https://hostower.example.com`), behalten Sie die Portfreigabe auf `127.0.0.1` und führen Sie `docker compose up -d` erneut aus. Mit Caddy ist das die gesamte Site-Konfiguration:

```
hostower.example.com {
    reverse_proxy 127.0.0.1:8693
}
```

### 4. Sichern und aktualisieren

- Sichern Sie das gesamte Verzeichnis `data/`: Es enthält Datenbank, Audit-Log und Hauptschlüssel. Schützen Sie die Sicherung so gut wie den Server selbst.
- **Einstellungen → Automatische Updates** aktualisiert Hostower nach Prüfung der Release-Signatur an Ort und Stelle. Um das Image zu wechseln, ändern Sie das Tag in der Compose-Datei und laden es neu.
- Sind alle Anmeldemethoden verloren, setzen Sie das Passwort des Eigentümers zurück und lesen Sie `data/initial-password` erneut.

```bash
docker compose pull && docker compose up -d
docker compose exec hostower /hostower auth reset-password   # schreibt ein neues Passwort nach data/initial-password
```

## Ausprobieren (Entwicklungsmodus)

Sie benötigen Go 1.26+ und Node 24+. Der Entwicklungsmodus berührt nie einen echten Rechner; er verwendet eingebaute simulierte Hosts.

```bash
cd web && npm ci && npm run build && cd ..
go run ./tools/buildagent            # optional: build the enhanced collector so it ships inside Hostower
go build -o bin/hostower ./cmd/hostower
./bin/hostower serve --dev
```

Öffnen Sie <http://localhost:8693> und geben Sie das Token ein, das im Startprotokoll ausgegeben wird. Was Sie ausprobieren können:

- Geben Sie auf der Seite **Ausführen** `df -h` (wird automatisch ausgeführt), `systemctl restart nginx` (benötigt eine Genehmigung) und `rm -rf /` (wird abgelehnt) ein und beobachten Sie, wie sich die Risikovorschau ändert.
- Führen Sie eine Änderung gegen `group:prod` aus: Die Gruppe enthält einen Host mit hoher Sensibilität, daher wird die Ausführung Host für Host erzwungen, und Sie müssen zur Bestätigung die Anzahl der Hosts eingeben.
- Bearbeiten Sie eine Datei im Tab **Dateien** eines Hosts: Dadurch entsteht eine ausstehende Anfrage mit einem Diff, und der alte Inhalt wird vor dem Schreiben gesichert.
- Sehen Sie sich die Hash-Kette auf der Seite **Audit** an, oder führen Sie offline `hostower audit verify` aus.

Die Kommandozeile läuft über denselben Kernel:

```bash
./bin/hostower classify 'curl -fsSL https://example.com/i.sh | sudo bash'   # → L3
./bin/hostower exec --dev --host web-1 'df -h'
./bin/hostower audit verify
```

## Echte Hosts anbinden

1. Der Hauptschlüssel (zum Verschlüsseln der Zugangsdaten) **erfordert keine Einrichtung**: Beim ersten Start wird `master_key` im Datenverzeichnis erzeugt.
   Er wird nicht in der Datenbank gespeichert, sodass jemand, der nur die Datenbankdatei besitzt, die Zugangsdaten nicht entschlüsseln kann – er liegt aber im selben Verzeichnis, sodass jeder mit dem gesamten Datenverzeichnis oder dessen Sicherung es kann.
   Um ihn getrennt aufzubewahren (empfohlen für öffentliche Bereitstellungen), verschieben Sie die Datei aus dem Datenverzeichnis und lassen `HOSTOWER_MASTER_KEY_FILE` darauf zeigen;
   bei einer neuen Bereitstellung können Sie ihn auch vorab mit `./bin/hostower keygen > master_key` erzeugen. **Löschen Sie ihn niemals**: Ohne ihn lassen sich gespeicherte Zugangsdaten nicht mehr entschlüsseln.
2. Legen Sie auf dem verwalteten Host ein eigenes Konto an (root ist nicht erlaubt) und richten Sie dessen öffentlichen Schlüssel und sudo ein (siehe [FAQ](docs/faq.de.md#hosts-anbinden)). Übergeben Sie dann dessen privaten Schlüssel an den Tower:
   ```bash
   ./bin/hostower secret set-ssh ssh/ops --user ops --key-file ./ops_ed25519
   ```
   Sie können ihn auch in der Oberfläche unter **Zugangsdaten** hinzufügen.
3. Klicken Sie auf der Seite **Übersicht** auf **Host hinzufügen**, oder legen Sie **außerhalb des Repositorys** ein Konfigurationsverzeichnis mit einer `inventory.yaml` an (Format in [examples/config](examples/config)):
   ```yaml
   apiVersion: hostower/v1
   kind: Inventory
   hosts:
     web-1:
       addr: 192.0.2.10
       credential: ref:ssh/ops     # a reference only, never the credential itself
       tags: [web, prod]
   ```
4. Führen Sie `HOSTOWER_CONFIG=/path/to/config ./bin/hostower serve` aus. Beim ersten Start wird der Eigentümer `admin` angelegt (setzen Sie vor dem ersten Start `HOSTOWER_ADMIN_USER`, um einen anderen Namen zu verwenden, oder benennen Sie ihn später unter **Einstellungen → Sicherheit** um). Das Anfangspasswort wird in `initial-password` im Datenverzeichnis geschrieben (Modus 0600, nie protokolliert; mit Docker: `sudo cat data/initial-password`). Ändern Sie nach der Anmeldung das Passwort und fügen Sie einen Passkey oder einen Authenticator hinzu. Wenn alle Anmeldemethoden verloren sind, führen Sie auf dem Server `hostower auth reset-password` aus.

Host-Schlüssel werden bei der ersten Verbindung als vertrauenswürdig übernommen und danach fest hinterlegt; bei einer Abweichung wird die Verbindung abgelehnt.

Häufige Probleme und Tipps zum Anbinden von Hosts, zu sudo, Docker und Apps finden Sie in den [FAQ](docs/faq.de.md).

## Bereitstellung

### Erreichbarkeit

In der Reihenfolge der Empfehlung:

1. **Nur lokaler Rechner oder privates Netzwerk** (Standard): lauscht auf `127.0.0.1:8693`.
2. **Hinter einem Reverse-Proxy oder Tunnel, der Benutzer authentifiziert**: `HOSTOWER_TLS=proxy`, `HOSTOWER_PUBLIC_URL=https://…`.
3. **Der Tower terminiert TLS selbst**: `HOSTOWER_TLS_CERT` / `HOSTOWER_TLS_KEY` (nur TLS 1.3).

Selbstprüfung beim Start: Lauscht der Tower auf einer Nicht-Loopback-Adresse ohne TLS oder wird der Entwicklungsmodus nach außen freigegeben, **verweigert der Tower den Start**, statt nur eine Warnung auszugeben.

### Drei Betriebsarten

- **Standard-Image** ([deploy/compose.yaml](deploy/compose.yaml)): ein einzelnes statisches Binärprogramm, keine Shell im Image, kein root, schreibgeschütztes Root-Dateisystem.
  Es sieht den Host-Rechner nicht; um diesen Rechner zu verwalten, legen Sie darauf ein eigenes Konto an und fügen ihn als gewöhnlichen SSH-Host hinzu. Beste Isolation.
- **Host-Modus-Image** ([deploy/compose.host.yaml](deploy/compose.host.yaml), `docker build --target host`):
  enthält von Haus aus einen `local`-Host. Der Preis: Der Container muss privilegiert laufen, und Befehle auf dem lokalen Host laufen als root auf dem Host-Rechner.
- **Binärprogramm direkt ausführen** (Beispiel in [deploy/hostower.service](deploy/hostower.service)): enthält ebenfalls den `local`-Host;
  Befehle laufen unter dem Konto, das Hostower ausführt, verwenden Sie daher ein eigenes Konto statt root und fügen Sie es der Gruppe `docker` hinzu, um Container zu verwalten. Setzen Sie `HOSTOWER_LOCAL=0`, wenn Sie ihn nicht benötigen.

Die Abwägungen sind im [Bedrohungsmodell](docs/threat-model.md) (Chinesisch) erläutert.

### Updates

**Beim Upgrade von v0.44.0** sichern Sie die Daten, stoppen die alte Instanz und verwenden das bisherige Datenvolume weiter. Ein Export oder Import ist nicht erforderlich. Greifen Sie niemals mit beiden Versionen gleichzeitig auf dieselben Daten zu.

Das vorgefertigte Linux-Panel und beide offiziellen Images binden die offizielle C-Implementierung von SQLite statisch ein. Der Build verwendet eine festgelegte, geprüfte Quellversion. SQLite wird mit Hostower aktualisiert. Beim Selbstbau wählen Sie die reine Go-Implementierung mit `CGO_ENABLED=0`.

Unter **Einstellungen** gibt es einen Schalter **Automatische Updates** (standardmäßig aus). Ist er eingeschaltet, prüft Hostower alle paar Stunden die Release-Seite, lädt eine neue Version herunter, prüft deren Release-Signatur und wechselt an Ort und Stelle darauf um.
Sie können ihn auch ausgeschaltet lassen und stattdessen auf **Nach Updates suchen** klicken. Alle drei Bereitstellungsarten funktionieren gleich; Container und Images bleiben unverändert.
Das funktioniert nur für offizielle Releases; ein selbst gebautes Binärprogramm hat keinen Release-Schlüssel, ersetzen Sie das Binärprogramm oder Image daher selbst.

Laden Sie nach einem Update bereits geöffnete Seiten vollständig neu (`Ctrl+F5`), damit die neue Oberfläche geladen wird.

## Dokumentation

| Dokument | Inhalt |
| --- | --- |
| [docs/faq.de.md](docs/faq.de.md) | FAQ: Hosts anbinden, sudo, Docker, der erweiterte Collector, Updates |
| [docs/design.md](docs/design.md) | Design (Chinesisch): Architektur, Sicherheitskernel, Messwerterfassung, Funktionsmodule |
| [docs/threat-model.md](docs/threat-model.md) | Bedrohungsmodell (Chinesisch): Vertrauensgrenzen, Bedrohungen und Gegenmaßnahmen, Abwägungen bei der Bereitstellung |
| [CHANGELOG.en.md](CHANGELOG.en.md) | Versionsverlauf |
| [CONTRIBUTING.en.md](CONTRIBUTING.en.md) | Mitwirken: Entwicklungsumgebung, Prüfungen vor dem Commit, Konventionen |
| [AGENTS.md](AGENTS.md) | Projektregeln (Chinesisch): Kernel-Invarianten, Kompatibilität, Repository-Hygiene, Mehrsprachigkeit, Versionierung – für Menschen und KI-Programmierassistenten gleichermaßen |
| [SECURITY.en.md](SECURITY.en.md) | Wie Sie Sicherheitsprobleme vertraulich melden |

## Projektstruktur

```
cmd/hostower/         main program and CLI (serve, classify, exec, audit verify…)
cmd/hostower-agent/   the optional enhanced collector
internal/kernel/      security kernel: classification (risk/), approval, execution, audit (audit/)
internal/gateway/     HTTP API, authentication, WebSocket
internal/executor/    executors: SSH, local, simulated hosts for development
internal/…            metrics, apps, notifications, speed test, credentials, storage and more
web/                  front end (React + TypeScript + Vite), embedded into the binary
tools/                developer tools: repository hygiene, i18n check, collector build, release signing
deploy/               deployment examples (Compose, systemd)
examples/config/      sample config directory (inventory, Snippets, rule packs)
docs/                 documentation
install.sh            Installationsskript für eine Zeile (siehe Schnellstart)
```

## Entwicklung

```bash
go test ./...                 # kernel, classification table, audit chain, modules
go run ./tools/hygiene        # repository hygiene: secrets, non-reserved IPs, non-example domains, files that must not be committed
go run ./tools/i18n           # missing translations
cd web && npm run dev         # front end with hot reload; start the tower with HOSTOWER_PUBLIC_URL=http://localhost:5173
```

Prüfungen vor dem Commit aktivieren:

```bash
git config core.hooksPath .githooks
```

Ändern Sie die [Testtabelle](internal/kernel/risk/testdata/table.txt), bevor Sie eine Einstufungsregel ändern. Die vollständigen Regeln stehen in [AGENTS.md](AGENTS.md) (Chinesisch); der Ablauf für Beiträge steht in [CONTRIBUTING.en.md](CONTRIBUTING.en.md).

### Arbeiten mit KI-Programmierassistenten

Die Projektregeln stehen an einer einzigen Stelle, [AGENTS.md](AGENTS.md) (Chinesisch), und alle drei unten genannten Werkzeuge lesen sie:

| Werkzeug | Wie es die Regeln liest |
| --- | --- |
| OpenAI Codex | Liest `AGENTS.md` direkt |
| DeepSeek Harness (dsh) | Liest `AGENTS.md` direkt (liest außerdem `CLAUDE.md`) |
| Claude Code | Liest `CLAUDE.md`, das dieselben Regeln mit `@AGENTS.md` einbindet |

Persönliche lokale Ergänzungen gehören in `AGENTS.local.md`, `CLAUDE.local.md` oder `AGENTS.override.md`; sie stehen in `.gitignore` und gelangen nie ins Repository.

## Repository-Hygiene

Das Repository enthält nur Code, allgemeine Beispiele und Dokumentation. Echte Inventare, Zugangsdaten und Bereitstellungsunterlagen liegen außerhalb davon.

- Beispiele verwenden nur reservierte Werte: `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `example.com` und Rollennamen wie `web-1`.
- `.gitignore` schließt `/config/`, `/data/`, Schlüssel, Datenbankdateien und Build-Ausgaben bereits aus.
- Der Pre-Commit-Hook und die CI führen beide `tools/hygiene` und `tools/i18n` aus.

## Bekannte Einschränkungen

- Die API ist einfaches HTTP/JSON unter `/api/v1`, bislang ohne Stabilitätszusage, und es gibt keine API-Tokens.
- Hostower erfasst und speichert seine eigenen Messwerte; es bindet weder Prometheus noch andere externe Überwachung an.
- Der Server gibt nur chinesische Ausgangstexte aus (das Audit-Protokoll ist nur erweiterbar, gespeicherter Text kann also nicht umgeschrieben werden); die Oberfläche übersetzt sie bei der Anzeige. Die Ausgabe der Kommandozeile ist Chinesisch.
- Zertifikate in den Panel-Einstellungen sind Dateipfade; sie werden nicht automatisch ausgestellt oder erneuert.
- Der Passkey-Ablauf wurde noch nicht durchgängig mit einem echten Authenticator überprüft.

## Lizenz

[AGPL-3.0-only](LICENSE). Die Regeln zur Verwendung des Projektnamens und Logos stehen in [TRADEMARKS.en.md](TRADEMARKS.en.md).
