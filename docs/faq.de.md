# FAQ

[简体中文](faq.md) | [繁體中文](faq.zh-TW.md) | [English](faq.en.md) | [日本語](faq.ja.md) | [한국어](faq.ko.md) | [Français](faq.fr.md) | **Deutsch**

Die häufigsten Probleme und Tipps beim Anbinden von Hosts, beim Installieren von Docker und beim Installieren von Apps. Hostnamen und Adressen in den Beispielen sind Platzhalter; ersetzen Sie sie durch Ihre eigenen.

- [Genehmigungen und Freigabemodi](#genehmigungen-und-freigabemodi)
- [Hosts anbinden](#hosts-anbinden)
- [sudo](#sudo)
- [Docker und Container-Apps](#docker-und-container-apps)
- [Sites, Zertifikate und Fail2ban](#sites-zertifikate-und-fail2ban)
- [Vernetzung: Tailscale und WireGuard](#vernetzung-tailscale-und-wireguard)
- [Erweiterter Collector](#erweiterter-collector)
- [Traffic-Kontingente](#traffic-kontingente)
- [Ressourcenalarme](#ressourcenalarme)
- [Speedtest und Leak-Prüfung](#speedtest-und-leak-prüfung)
- [Hostower aktualisieren](#hostower-aktualisieren)

---

## Genehmigungen und Freigabemodi

### Muss ich jeden Vorgang, den ich selbst auf einer Seite einreiche, noch eigens genehmigen?

Sie müssen nicht mehr zur Anfragenseite wechseln. Nachdem Sie einen Vorgang auf einer Seite abgesendet haben:

- **L1 (Änderungen)** läuft sofort. Abschalten lässt sich das auf diesem Gerät unter **Einstellungen → Sicherheit → Eigene Vorgänge**; dann erscheint zuerst eine Bestätigung.
- **L2 (hohes Risiko)** öffnet direkt eine Bestätigung: Hostnamen eingeben, Identität mit Passkey oder Authenticator-Code bestätigen, und der Vorgang läuft, während Sie auf der Seite bleiben.
- **L3 (am gefährlichsten)** muss weiterhin auf der Anfragenseite Punkt für Punkt geprüft und genehmigt werden.

Das Audit-Protokoll hält wie gewohnt fest, wer genehmigt hat. Nur lesende Vorgänge (L0) laufen ohnehin direkt.

### Können von der KI eingereichte Vorgänge ohne meine Genehmigung laufen?

Ja, über einen **Freigabemodus** pro Host (**Einstellungen → Sicherheit → Freigabemodi der Hosts**):

- **Freigabe** (Standard): Jede von der KI eingereichte Änderung wartet auf Sie.
- **Automatisch**: Von der KI eingereichte L1-Vorgänge laufen direkt; L2 wartet weiterhin auf Sie.
- **Vollzugriff**: Von der KI eingereichte L1- und L2-Vorgänge laufen beide direkt.

Nach Modus ausgeführte Anfragen werden im Audit-Protokoll als **Freigabe per Richtlinie** vermerkt, mit Angabe, wer den Modus jedes Hosts wann gesetzt hat. L3 läuft in keinem Modus automatisch, und die KI kann nicht an Ihrer Stelle genehmigen: Die MCP- und Chat-Zugänge haben kein Genehmigungswerkzeug. **Vollzugriff** nur für Testrechner verwenden, die sich jederzeit neu aufsetzen lassen.

Auch verschiedene Assistenten auf demselben Host können sich unterscheiden, zum Beispiel **Freigabe** für Claude Code und **Automatisch** für einen Überwachungsassistenten: Unter **Einstellungen → Sicherheit → Freigabemodi der Assistenten** ist jede Zeile ein Assistent (ein Token), gefolgt von seinem Standard und dem Modus, der auf jedem Host gerade gilt; ein Klick ändert ihn. Bei vielen Hosts erscheinen nur die eigens gesetzten, die übrigen stehen unter **N weitere**. Jeder Assistent nimmt den ersten gesetzten: seine Einstellung für diesen Host → sein Standard → der Modus des Hosts; der Host des Panels ist von Assistenten-Standards nicht betroffen. Nach einmaliger Bestätigung Ihrer Identität können Sie einige Minuten lang weitere ändern, ohne erneut zu bestätigen. Wird das Token eines Assistenten widerrufen, verschwinden seine Einstellungen (beim Neuverbinden per Klick mit neuem Token bleiben sie erhalten).

### Wie führe ich einen Befehl nach Zeitplan aus? Und wenn niemand da ist, um zu genehmigen?

Legen Sie auf der Seite **Zeitpläne** eine Aufgabe an: Zeit (Cron mit fünf Feldern, zum Beispiel `30 3 * * *` für täglich 03:30), Zeitzone und Hosts wählen und einen Befehl schreiben. Nur der Eigentümer kann Aufgaben anlegen. Zur geplanten Zeit wird der Befehl genau wie eine manuelle Anfrage eingestuft und protokolliert.

**Speichern heißt genehmigen**:

- **Nur lesend (L0)**: einfach speichern, der Befehl läuft zur geplanten Zeit.
- **Ändert den Host (L1, L2)**: Beim Speichern bestätigen Sie einmal Ihre Identität; danach läuft die Aufgabe zur geplanten Zeit ohne Genehmigung pro Lauf, und das Audit vermerkt „Durch Vorabgenehmigung freigegeben“ mit Angabe, wer wann genehmigt hat.
- **Verboten (L3)**: kann keine geplante Aufgabe werden.

Die Genehmigung ist an den Inhalt gebunden: Wer Zeit, Zone, Hosts oder Befehl ändert, bestätigt die Identität erneut, und die Genehmigung gilt dann für den geänderten Inhalt. Umbenennen, Deaktivieren oder Aktivieren braucht keine Bestätigung. Auf der Aufgabenkarte können Sie die **Genehmigung widerrufen**; danach erzeugt jeder Lauf eine Anfrage, die auf Genehmigung wartet.

Ein Lauf wird übersprungen, solange die Anfrage des vorigen Laufs nicht abgeschlossen ist; Läufe, die während eines Stillstands des Panels fällig waren, werden nicht nachgeholt; während einer Ausführungspause wird nichts ausgelöst.

„Letzte Läufe“ auf der Aufgabenkarte zeigt die letzten 10 Ergebnisse. Aufgeklappt sehen Sie die letzten 20 mit Zeitpunkt, Dauer, Fehlergrund und Anfrage; zwei oder mehr Fehlschläge hintereinander werden markiert. Zum Ausprobieren dient „Jetzt ausführen“: Der gespeicherte Befehl wird als Ihre eigene Anfrage eingereicht und wie jede manuelle genehmigt; der Zeitplan bleibt davon unberührt. Das geht auch bei deaktivierten Aufgaben.

Eine Aufgabe ist ein Befehl. Für mehrere Schritte schreiben Sie `a && b` oder legen sie in ein Skript auf dem Host und rufen es auf (womit Sie auch jedem vertrauen, der dieses Skript ändern kann).

### Welche Vorgänge sind L3? Die KI bleibt beim Installieren von Software an L3 hängen

Nur diese Arten sind L3, und im normalen Betrieb trifft man sie kaum:

- **System zerstören**: `rm -rf /`, kritische Systemverzeichnisse wie `/etc` löschen oder verschieben, ihre Rechte rekursiv ändern.
- **Datenträger überschreiben**: `dd` auf ein Blockgerät, `mkfs`, `wipefs`, `fdisk`, `parted`.
- **Geheimnisse lesen oder hinausschaffen**: private SSH-Schlüssel, `/etc/shadow`, private Zertifikatsschlüssel, Cloud-Zugangsdaten, private WireGuard-Schlüssel.
- **Heruntergeladenes direkt ausführen**: `curl … | sh`, `bash <(curl …)`.
- **Fork-Bomben**.

Am häufigsten trifft man auf das direkte Ausführen von Heruntergeladenem, weil viele offizielle Installationsbefehle so geschrieben sind. In getrennten Schritten ist es kein L3: zuerst mit `curl -fsSL -o /tmp/install.sh https://…` in eine Datei herunterladen (L1), mit `cat /tmp/install.sh` prüfen (L0), dann `sh /tmp/install.sh` einreichen (L1). Die MCP-Anweisungen sagen der KI das bereits; auf Hosts im Modus **Automatisch** oder **Vollzugriff** laufen diese Schritte per Richtlinie direkt.

## Hosts anbinden

### Warum dürfen SSH-Zugangsdaten nicht root verwenden?

Hostower hält „die Schlüssel zu allen Hosts“, deshalb braucht jeder Host ein weiteres Tor, das Hostower selbst nicht öffnen kann:

1. **Den Schaden begrenzen, falls das Panel kompromittiert wird**: Gelangen Datenbank und Hauptschlüssel nach außen, erhält ein Angreifer die privaten Schlüssel, die Hostower speichert. Ein root-Schlüssel bedeutet volle Kontrolle über den Host; ein eingeschränktes Konto kann nur tun, was sudo erlaubt.
2. **Die Einstufung kann nie perfekt sein**: Die Risiko-Engine muss Shell parsen, und es kann immer eine Umgehung geben, an die niemand gedacht hat. sudo-Einschränkungen werden vom System des Hosts selbst durchgesetzt – eine unabhängige zweite Verteidigungslinie.
3. **Das interaktive Terminal wird nicht Befehl für Befehl eingestuft**: Das Öffnen eines Terminals erfordert eine L2-Genehmigung und wird vollständig aufgezeichnet, aber die darin eingegebenen Befehle werden nicht einzeln eingestuft. Als root angemeldet ist nach der Genehmigung alles möglich.
4. **Betriebspraxis**: Viele Systeme verbieten root-Anmeldungen per SSH standardmäßig; mit einem eigenen Konto zeigen `auth.log` und das sudo-Protokoll des Hosts genau, was Hostower getan hat.

Das ist eine feste Regel: Der Benutzername `root` wird sofort abgelehnt.

### Mein neuer Server hat nur ein root-Passwort oder einen root-Schlüssel. Kann ich ihn direkt im Panel einbinden?

Ja. Wählen Sie in **Host hinzufügen** unter **Anmeldung am Host** die Option **Neuen Server mit root einbinden** und geben Sie Adresse und root-Passwort (oder privaten Schlüssel) ein. Hostower

1. erzeugt einen neuen Schlüssel für diesen Host und speichert ihn als Zugangsdaten `ssh/<Hostname>` mit Anmeldename `hostower`;
2. fügt den Host hinzu und stellt eine Einbindungsanfrage (hohes Risiko, L2): Konto `hostower` anlegen, den öffentlichen Schlüssel hinterlegen, sudo ohne Passwort einrichten (zuerst mit `visudo` geprüft), den Hostnamen in `/etc/hosts` eintragen und das Konto in die Gruppe docker aufnehmen, falls es sie gibt;
3. meldet sich nach Ihrer Bestätigung und Freigabe auf der Webseite **dieses eine Mal** mit den root-Zugangsdaten an und verbindet sich danach als `hostower`.

Das eingegebene root-Passwort bzw. der Schlüssel gilt nur für diese eine Anfrage: Er liegt nur im Speicher des Panels und wird verworfen, sobald die Anfrage ausgeführt, abgelehnt oder nicht innerhalb von 10 Minuten freigegeben wurde. Er wird nie in Datenbank, Logs oder Audit geschrieben (das Audit vermerkt nur, dass einmalige Zugangsdaten verwendet wurden und ob Passwort oder Schlüssel). Für einen neuen Versuch geben Sie ihn erneut ein. Die SSH-Anmeldung von root bleibt unverändert; ob Sie sie abschalten, entscheiden Sie.

### Wie lege ich ein eigenes Konto für Hostower an?

Auf dem verwalteten Host, als root:

```bash
useradd -m -s /bin/bash hostower
mkdir -p /home/hostower/.ssh
echo 'ssh-ed25519 AAAA… (public key)' >> /home/hostower/.ssh/authorized_keys
chown -R hostower:hostower /home/hostower/.ssh
chmod 700 /home/hostower/.ssh
chmod 600 /home/hostower/.ssh/authorized_keys
```

Richten Sie dann sudo ein (nächster Abschnitt) und fügen Sie in Hostower unter **Zugangsdaten** SSH-Zugangsdaten hinzu: Benutzername `hostower` und der private Schlüssel, der zum obigen öffentlichen Schlüssel passt (der gesamte Block von `-----BEGIN` bis `-----END`).

### root kann sich bereits mit einem Schlüssel anmelden. Braucht das neue Konto eine eigene Schlüsseleinrichtung?

Ja. Öffentliche Schlüssel gelten pro Konto: Jedes Konto vertraut nur den Schlüsseln in seiner eigenen `~/.ssh/authorized_keys`, und `/root/.ssh/authorized_keys` gilt nur für root.

Zwei Möglichkeiten:

- **Empfohlen: einen eigenen Schlüssel für Hostower erzeugen.** Verwenden Sie für root weiterhin Ihren ursprünglichen Schlüssel; dieser private Schlüssel bleibt bei Ihnen und wird nie an Hostower übergeben.

  ```bash
  ssh-keygen -t ed25519 -f hostower_key -N ""
  ```

  Tragen Sie den Inhalt von `hostower_key.pub` in die `authorized_keys` des Kontos hostower ein und den Inhalt von `hostower_key` in die Zugangsdaten in Hostower.
- **Schnell: die öffentlichen Schlüssel von root kopieren.**

  ```bash
  cp /root/.ssh/authorized_keys /home/hostower/.ssh/
  ```

  Der Preis: Mit demselben privaten Schlüssel kann man sich sowohl als hostower als auch als root anmelden, ein Leck bei Hostower ist also ein root-Leck. Wenn Sie so vorgehen, setzen Sie `PermitRootLogin no` in `/etc/ssh/sshd_config` und starten Sie sshd neu. Stellen Sie vorher sicher, dass Sie sich als hostower anmelden und mit `sudo -i` zu root wechseln können, damit Sie sich nicht selbst aussperren.

### Ich weiß nicht mehr, welcher öffentliche Schlüssel zu meinem privaten Schlüssel gehört

Leiten Sie ihn auf dem Computer ab, auf dem der private Schlüssel liegt:

```bash
ssh-keygen -y -f private_key_file
```

### Fehler: `ssh: unable to authenticate, attempted methods [none publickey]`

Die Netzwerkverbindung funktioniert, aber der Host akzeptiert diesen privaten Schlüssel nicht. Prüfen Sie, vom häufigsten zum seltensten Fall:

1. **Der öffentliche Schlüssel steht nicht in den `authorized_keys` dieses Kontos.** Prüfen Sie es mit `sudo cat /home/hostower/.ssh/authorized_keys`; „No such file or directory“ bedeutet, dass er nie hinzugefügt wurde.
2. **Die Berechtigungen sind zu offen**: sshd ignoriert solche Schlüssel stillschweigend. `.ssh` muss 700 sein und `authorized_keys` 600, beide im Besitz des Kontos.
3. **Falscher Benutzername**: Der Benutzername in den Zugangsdaten muss das Konto sein, in dem der öffentliche Schlüssel liegt.
4. **Der private Schlüssel wurde unvollständig eingefügt**: Die erste oder letzte Zeile fehlt, oder Zeilenumbrüche gingen verloren.

Testen Sie von Ihrem eigenen Computer aus:

```bash
ssh -i private_key_file -o IdentitiesOnly=yes hostower@192.0.2.10
```

Schlägt auch das fehl, lesen Sie das sshd-Protokoll auf dem Host:

```bash
sudo journalctl -u ssh -u sshd -n 30 --no-pager
```

`bad ownership or modes` bedeutet ein Berechtigungsproblem; `Invalid user` bedeutet einen falschen Benutzernamen. Wenn Sie sich anmelden können, Hostower aber nicht, fügen Sie den privaten Schlüssel unter **Zugangsdaten** erneut ein.

Ist das Problem behoben, ist nichts weiter zu tun: Hostower verbindet sich automatisch neu.

### Fehler: Der Host-Schlüssel stimmt nicht mit dem der ersten Verbindung überein

Hostower speichert den Schlüssel eines Hosts bei der ersten Verbindung und verweigert die Verbindung, wenn er sich später ändert. Möglicherweise fängt jemand die Verbindung ab, oder der Host wurde neu installiert. Sobald Sie eine Neuinstallation bestätigt haben, löschen Sie den alten Eintrag auf dem Rechner, auf dem Hostower läuft:

```bash
hostower hostkey forget web-1
```

### Kann ich nach dem Löschen eines Hosts seinen Namen für eine andere Maschine verwenden?

Ja. Wenn Sie einen Host auf seiner Detailseite löschen, wird alles, was unter seinem Namen gespeichert ist, mitgelöscht: der festgehaltene SSH-Hostschlüssel, der Status der Anmeldung mit kurzlebigen SSH-Zertifikaten, der Freigabemodus, Traffic-Kontingent und -Statistik, der Alias, Hinweisprotokolle, Panel-Adressen von Apps, der Monitoring-Verlauf und Speedtest-Ergebnisse. Eine neue Maschine unter demselben Namen beginnt neu: Sie wird nicht wegen eines abweichenden Schlüssels abgelehnt und übernimmt keine Einstellungen der alten. Anfrageverlauf und Audit bleiben erhalten (das Audit wird nur ergänzt), Einträge der alten Maschine tragen also weiter diesen Namen. Ein Host, auf den noch geplante Aufträge zielen, lässt sich nicht löschen; ändern oder löschen Sie diese Aufträge zuerst, damit sie nicht auf der neuen Maschine laufen.

### Wie gebe ich einem Host einen Anzeigenamen?

Neben dem Titel auf der Detailseite des Hosts gibt es „Alias“. Dort einen Namen eingeben (höchstens 32 Zeichen) und speichern; er gilt sofort. Ändern und entfernen lässt er sich an derselben Stelle. Auch Hosts aus der Konfigurationsdatei und die Maschine, auf der das Panel läuft, können einen Alias bekommen.

- **Wo der Alias erscheint**: in Aleph, in Benachrichtigungen, in Antworten des Telegram-Bots und als `hostower_host_alias` in den Metriken. Benachrichtigungen, die auf eine Genehmigung warten, schreiben „Alias (ursprünglicher Name)“, damit die Maschine eindeutig bleibt.
- **Wo der ursprüngliche Name bleibt**: bei Genehmigungen, Befehlen, Terminals, Freigabemodi und Audit im Panel. Übersicht, Hostliste, Host-Umschalter und Anfragedetails zeigen den Alias klein hinter dem ursprünglichen Namen, und die Hostsuche findet auch den Alias. Wenn eine Genehmigung die Eingabe des Hostnamens verlangt, ist es weiterhin der ursprüngliche.
- Hosts ohne Alias erscheinen überall mit ihrem ursprünglichen Namen. In Befehlen an den Telegram-Bot geht beides.
- Ein Alias darf nicht mit dem Namen oder Alias eines anderen Hosts übereinstimmen. Groß- und Kleinschreibung, vollbreite Zeichen und die Art des Strichs machen keinen Unterschied.

---

## sudo

### Sollte das Konto sudo haben? Wie richte ich es ein?

Pakete installieren, Docker installieren und die Firewall ändern erfordern root. Ein Konto ohne root-Rechte verwendet `sudo -n` (ohne Passwort; es wartet nie auf eine Passworteingabe). Zwei Möglichkeiten:

**Möglichkeit 1: sudo ohne Passwort für alles (am einfachsten)**

```bash
echo 'hostower ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/hostower
chmod 440 /etc/sudoers.d/hostower
visudo -c
```

Führen Sie immer `visudo -c` aus und achten Sie auf `parsed OK`: Eine fehlerhafte sudoers-Datei kann sudo vollständig unbrauchbar machen.

Damit kann das Konto nahezu alles, was root kann. Der Schutz kommt von Hostower selbst: Jede Änderung wird eingestuft, von Ihnen genehmigt und auditiert. Gegenüber einer direkten Anmeldung als root bleiben zwei Vorteile: root-Anmeldungen per SSH lassen sich deaktivieren, und die Protokolle zeigen, welche Aktionen von Hostower stammen.

**Möglichkeit 2: nur bestimmte Befehle erlauben (Allowlist)**

Geeignet, wenn Hostower nur wenige Dinge tun soll, zum Beispiel:

```
hostower ALL=(root) NOPASSWD: /usr/bin/systemctl, /usr/bin/journalctl
```

Beachten Sie, dass Befehle wie `env`, `tee`, `docker` und `sh` es erlauben, beliebige Befehle auszuführen oder beliebige Dateien zu schreiben; sie auf die Liste zu setzen, entspricht also Möglichkeit 1. Funktionen wie **Docker installieren** benötigen genau diese Befehle und funktionieren daher nur mit Möglichkeit 1.

**Prüfen, ob es funktioniert:**

```bash
su - hostower -c 'sudo -n true && echo ok'
```

### Ältere Systeme melden `you must have a tty`

Auf älteren Systemen wie CentOS 7 kann sudoers `Defaults requiretty` enthalten. Schalten Sie es für dieses Konto ab:

```bash
echo 'Defaults:hostower !requiretty' >> /etc/sudoers.d/hostower
visudo -c
```

---

## Docker und Container-Apps

### Wie aktiviere ich den Remote-Browser für Aleph? Braucht Hermes ihn auch?

1. Wählen Sie bei der Installation von Aleph **Remote-Browser aktivieren**. Öffnen Sie bei einer bestehenden Instanz **Installiert → Einstellungen bearbeiten** und behalten Sie die bisherige Passphrase bei. Prüfen Sie die Vorschau, senden Sie den Antrag und bestätigen Sie ihn. Erforderlich sind Linux mit Benutzer-Namespaces und Docker Compose v2. Der Browser nutzt höchstens 1,5 CPU-Kerne und 1,5 GiB RAM.
2. Fügen Sie in Aleph unter **Einstellungen → Zugangsdaten → Konten zum Veröffentlichen** ein Konto für Xiaohongshu oder Douyin hinzu. Wählen Sie **Remote-Browser** und melden Sie sich an. Hostower verbindet jede Instanz mit einem eigenen Browser, ohne weitere Ports zu öffnen. Bestätigen Sie vor dem Veröffentlichen Konto und Inhalt.
3. Beim Deaktivieren bleiben die Anmeldedaten erhalten. Um sie zu löschen, wählen Sie vorher **Remote-Anmeldung löschen**. Schützen Sie bei Sicherungen und Umzügen das Volume `creator-profiles`, das die Anmeldedaten enthält.

Hermes startet seinen integrierten Browser bei Bedarf. Die Einstellung der Chatoberfläche ist davon unabhängig. Hermes verwendet keine Aleph-Sitzungen zum Veröffentlichen. Fehlt das Werkzeug, prüfen Sie die Berechtigungen der Plattform auf dem Host mit `docker exec -it <Instanzname> hermes tools`.

![Wie aktiviere ich den Remote-Browser für Aleph? Braucht Hermes ihn auch?](images/screenshots/en/aleph-browser.png)

### Wie kann ein einzelner Hermes-Assistent in Aleph nach Ressourcen suchen?

**Beide Instanzen in Hostower verbinden.** Du brauchst Aleph v0.35.0 und die Hermes-Containervorlage `1.1.1-6`. Melde dich als Hostower-Eigentümer an, sobald beide Container laufen. Verwende für jede Person separate Instanzen.

1. Öffne **Apps → Installiert**. Wähle bei Aleph **Hermes verbinden** oder bei Hermes **Aleph verbinden**. Suche nach Hostnamen, Alias oder Containernamen. Container auf demselben Host stehen ganz oben. Prüfe auf beiden Seiten den Host- und Instanznamen.
2. Prüfe die Verbindungsart und den Hermes-API-Schlüssel. Ist kein Schlüssel vorausgewählt oder hat er sich geändert, wähle das App-Secret dieser Instanz. Klappe die Schritte zur Prüfung auf. Warte, bis alle laufenden Antworten abgeschlossen sind, und klicke auf **Zur Genehmigung einreichen**. Nach der Freigabe werden beide Container neu erstellt.
3. Öffne in Aleph **Download-Suche → Assistentenzugriff** und erteile jedem Assistenten einzeln die gewünschten Rechte. Warte ein bis zwei Minuten und teste die Suche in einem neuen Chat. Zum Trennen entziehst du zuerst in Aleph die entsprechenden Assistentenrechte. Öffne dann die Verbindung auf einer der beiden Seiten, wähle **Verknüpfung aufheben** und beantrage die Freigabe.

Das Verknüpfen und Trennen erfordern eine L3-Freigabe. Beim Einreichen wird nur eine Anfrage angelegt. Vor der Ausführung prüft der Eigentümer beide Instanzen und die Schritte auf der Detailseite, gibt den Bestätigungstext ein und bestätigt seine Identität einmal per Passkey oder Einmalcode.

**Bereits verbunden?** Aktualisiere die Hermes-Containervorlage unter **Installiert**. Verbindungen und Berechtigungen bleiben erhalten. Bei einer separaten Hermes-Installation aktualisiere das gesamte unten genannte Plugin-Verzeichnis einschließlich `aleph-resources/SKILL.md` und starte das Gateway neu. Der Skill enthält nur Anweisungen und erteilt keine Such- oder Downloadrechte.

Wähle in Aleph unter **Einstellungen → Fähigkeiten → Ressourcen finden und speichern** die Hermes-Instanz und den Assistenten aus. Wenn ein Plugin-Update nötig ist, aktualisiere die Hermes-Containervorlage und lade die Liste neu. Läuft noch das alte Plugin, starte das Gateway neu, wenn es gerade keine Anfragen bearbeitet.

**Die Ressourcensuche hat eine eigene Skill-Version.** Das Plugin stellt die verfügbare Version bereit. Jeder Assistent hat seine eigene Kopie. Beim Aktualisieren bleibt die Installationsart erhalten.

- Beim Erteilen der Berechtigung automatisch installierte Skills werden beim erneuten Verbinden oder Prüfen der Verbindung aktualisiert. Das Trennen entfernt nur unveränderte automatische Installationen.
- Manuell installierte Skills bleiben beim Trennen erhalten und müssen manuell aktualisiert werden. Nach einer Deinstallation ist eine manuelle Neuinstallation nötig.
- Eigene Dateien und manuelle Änderungen bleiben erhalten. Das Plugin verhindert auch ein Downgrade und ersetzt bei gleicher Versionsnummer keine abweichenden Inhalte.

**Warum sucht Aleph erneut?** Der Assistent benötigt die Berechtigung zum Speichern und muss bei der Suche den Zuordnungscode der aktuellen Runde mitsenden. Aktualisiere das Plugin `aleph-link` auf `1.2.1` und den Ressourcen-Skill auf `1.0.1`. Bei reiner Suchberechtigung, älteren Clients oder abgelaufenen Treffern bleibt eine neue Suche nötig. Bei delegierten Aufgaben gelten die Rechte des ausführenden Assistenten.

**Keine Speicheranfrage im Chat?** Prüfe vor einem erneuten Versuch die **Downloads** in Aleph. Bei einer Delegation braucht der speichernde Assistent eine eigene Berechtigung und muss den Zuordnungscode der aktuellen Nachricht zurückgeben. Fehlt der Code oder lässt sich die Instanz nicht verifizieren, bearbeite die Anfrage unter Downloads.

**Ein laufender Chat verwendet noch die alten Anweisungen?** Falls Hermes die Aktualisierung von Prompts unterstützt, lädt der betreffende Agent die in Hostower gespeicherten Anweisungen bei der nächsten Nachricht neu. Der Verlauf bleibt erhalten. Schlägt die Aktualisierung fehl, speichere erneut. Bei älteren Hermes-Versionen öffne einen neuen Chat.

**Ein Avatar fehlt unter „Direkt mit Hermes verbunden“?** Prüfe, ob Aleph ein Chat-Token für dieses Hostower hat, die Instanzen verknüpft sind und Hermes online ist. Aktualisiere die Assistentenliste. Bestehende Verknüpfungen bleiben gültig. Der Standardassistent trägt das Hermes-Logo. Wenn Aleph die Instanz nicht eindeutig zuordnen kann, zeigt es einen festen lokalen Avatar. Gleichnamige Assistenten anderer Instanzen bleiben unberücksichtigt.

**Welche Adresse soll ich verwenden?**

- **Gleicher Host.** Die beiden Container erhalten ein eigenes privates Docker-Netz. Lass bei einer Neuinstallation die vertrauenswürdige Aleph-Adresse leer. Eine Domain ist nicht erforderlich.
- **Verschiedene Hosts.** Hostower sucht zuerst nach einem nutzbaren Tunnel zwischen den Hosts. Ist keiner verfügbar, richte die öffentliche HTTPS-Adresse von Aleph ein. Hostower sucht auf dem Hermes-Host nach genau einem HTTPS-Reverse-Proxy, der auf den API-Port dieser Instanz verweist.
- **Manuelle Eingabe.** Gib nur die HTTPS-Basisadresse der Hermes-API ohne Pfad, Parameter oder abschließenden Schrägstrich ein. In Aleph muss bereits eine Verbindung zu dieser Hermes-Instanz bestehen. Adresse und API-Schlüssel müssen exakt mit der gespeicherten Verbindung übereinstimmen.

**Direkte Kopplung älterer Versionen weiterverwenden.** Manuelle Einstellungen bleiben erhalten. Vertraut Hermes bereits einer anderen Adresse, prüfe zuerst die öffentliche Adresse von Aleph. Für die direkte Kopplung wählst du in den Einstellungen des Hermes-Containers eine für Hermes erreichbare, vertrauenswürdige Aleph-Adresse aus oder trägst sie ein, etwa `https://aleph.example.com`. Nach der Freigabe können Clients mit dem primären API-Schlüssel dieser Instanz die Assistentenrechte für diese Adresse verwalten. Verbinde Aleph mit der Hermes-API und vergib die Rechte für jeden Assistenten einzeln. Das Leeren des Felds deaktiviert nur die direkte Kopplung. Entziehe die Rechte in Aleph.

Bei einem Verbindungsabbruch während der Einrichtung oder des Schlüsselwechsels versuche es in derselben Aleph-Instanz erneut. Hermes behält die bisherigen Einstellungen, bis Aleph die Änderung bestätigt oder zurücknimmt. Die Wiederherstellung erhält andere Einstellungen und stoppt bei manuellen Änderungen am verwalteten MCP-Eintrag oder an der Schlüsselvariablen. Verbinde ältere Profile mit derselben Variablen wie der Standardassistent zuerst über Hostower neu. Ein beschädigter Berechtigungsdatensatz kann andere Assistenten in derselben Instanz blockieren, bis er repariert ist.

**Eigenständige Hermes-Installation.** Kopiere unter Linux mit Hermes v1.1.1 das gesamte [Verzeichnis aleph-link](../internal/apps/aleph-link) nach `$HERMES_HOME/plugins/aleph-link`. Setze `HERMES_ALEPH_URL=https://aleph.example.com` in der Gateway-Umgebung auf deine Aleph-Adresse. Aktiviere den API-Server mit Schlüsselauthentifizierung, führe `hermes plugins enable aleph-link` aus und starte das Gateway neu. Die Installation im Standardprofil genügt. Verwende pro Instanz ein eigenes Volume, einen eigenen API-Schlüssel und einen festen, eindeutigen Wert für `HERMES_ALEPH_INSTANCE`, etwa `hermes-a`. Beim Klonen eines gekoppelten Volumes werden Identität und Schlüssel mitkopiert.

**Warum funktioniert der Chat, aber der Assistent schreibt nicht von sich aus?** Richte für diesen Assistenten eigene Modellzugangsdaten ein. Bei der Prüfung kann er weder die Anmeldung des Standardprofils nutzen noch einen Befehl zum Abrufen eines Schlüssels ausführen. Das Modell erhält bis zu acht aktuelle Nachrichten, die Persönlichkeit des Assistenten und Auszüge aus dem aktivierten lokalen Gedächtnis. Es kann auf eine Nachricht verzichten. Die Prüfung nutzt keine Werkzeuge und schreibt nichts in die Gespräche oder das Gedächtnis von Hermes.

Mit einem Hostower-Chat-Token funktioniert das nur in Einzelchats mit verwalteten Hermes-Containern. Die Vertraulichkeitsstufe des Hosts muss unter „Hoch“ liegen. Das Token muss auf diesem Host L1-Aktionen automatisch erlauben (Automatisch oder Vollzugriff). Hostower verzeichnet Prüfungen und Ergebnisse in den Anfragen und im Auditprotokoll. Wenn du beim Aktualisieren des Containers das Datenvolume behältst, bleiben die Einstellungen erhalten. Löschst du das Volume und legst es neu an, wähle den Assistenten erneut aus und tausche zunächst eine Nachricht mit ihm aus.

**Kopplung über Hostower**

1. Erteile jedem Assistenten in der Ressourcensuche von Aleph eine eigene Berechtigung. **Nur suchen** erlaubt ausschließlich Suchanfragen. Bei **Nach Bestätigung** gibst du Downloads in Aleph frei. **Automatisch speichern** erlaubt direkte Downloads in einen freigegebenen Ordner. Verwende pro Nutzer eine eigene Hermes-Instanz, denn Assistenten im selben Container teilen sich ein Dateisystem.
2. Hinterlege ab Aleph v0.15.0 das Hostower-Chat-Token in Aleph. Wähle unter **Zugriff gewähren** einen erreichbaren Hermes-Assistenten nach Host und Instanz aus oder lege mit **Neuer Bot** einen an. Instanz und Profil unterscheiden gleichnamige Assistenten. Erlaube Pop-ups und wähle **Zulassen und koppeln**. Erst wenn der Hostower-Eigentümer Herkunft, Assistent und Rechte bestätigt, stellt Aleph den Schlüssel aus. Die Verbindungsanfrage muss der Eigentümer anschließend selbst freigeben. Das Chat-Token erlaubt keine Freigabe.

   Bei älteren Aleph-Versionen oder zur manuellen Einrichtung öffne bei den installierten Apps für Prowlarr **Ressourcenverbindungen** und wähle die Aleph- und Hermes-Container nach Host aus. Alternativ kannst du in Hermes mit **Aleph-Ressourcen verbinden** beginnen. Wähle den Standardassistenten oder ein Profil. Für einen anderen Host wähle die entfernte Aleph-Instanz oder gib ihre erreichbare HTTPS-Adresse mit der Endung `/agent-resources` ein. Wähle die erteilten Rechte, speichere den Schlüssel des Assistenten und beantrage nach der Vorschau die Freigabe.
3. Nach der Freigabe überprüft Hostower Rechte und Werkzeuge und testet die Verbindung. Warte, bis alle Antworten fertig sind. Ein einzelnes Profil wird separat neu geladen. Beim Standardassistenten startet die gesamte Instanz neu. Auf demselben Host nutzt Hostower ein eigenes internes Docker-Netzwerk und stellt die Verbindung beim Upgrade wieder her.

Die Verbindungsprüfung fragt beim lokalen Hermes-Gateway ab, ob der gewählte Assistent bereit ist. Anschließend testet sie seine Einstellungen und ruft die Werkzeugliste ab. Die angezeigte Berechtigungs-ID gilt für diesen Test. Das Gateway gibt die ID einer laufenden Sitzung nicht aus. Bestehende Chats können ältere Einstellungen verwenden. Prüfe bei einem Abbruch zuerst die Anfrage. Kopple bei einem Schlüssel- oder Moduswechsel über die vorhandene Berechtigung in Aleph erneut. Der neue Schlüssel macht den alten ungültig. Behalte die Berechtigung und teste die Suche in einem neuen Chat.

Bevor du die Adresse änderst oder einen Assistenten löschst, widerrufe den Zugriff in Aleph, trenne hier die Verbindung und lösche den App-Schlüssel separat. Wähle bei einer Unterbrechung **Unterbrochene Einrichtung wiederherstellen**.

### Eigenständiger Suchadapter

1. Wähle im Katalog **Eigenständiger Suchadapter**, dann Host und Prowlarr-Instanz. Gib den API-Schlüssel ein. Lokal brauchst du keine Domain. Für andere Hosts leitest du HTTPS an den lokalen Port weiter (Standard `127.0.0.1:8661`). Behalte `/agent-resources` und den Header `Authorization` bei. Trage die HTTPS-Adresse ohne Pfad ein.
2. Wähle beim Hinzufügen einer Freigabe den Host, den Hermes-Container und den Assistenten. Bis zu 32 Freigaben sind einzeln widerrufbar. Indexer, Verlauf und Abfragelimit sind gemeinsam. Prüfe die Vorschau und lasse die Installation genehmigen. Verbinde und prüfe jeden Assistenten über **Hermes verbinden** am Adapter. Spätere Änderungen in den Einstellungen anwenden.
3. Jeder Assistent erhält nur seinen eigenen Schlüssel. Widerrufe die Freigabe und wende sie an, bevor du Verbindung und App-Schlüssel löschst. Der Adapter verwendet Aleph mit `-search-only`. Für Lumibox musst du mit Speicherrecht in der Aleph-Vollversion erneut suchen und den Treffer auswählen.
4. Freigaben lassen sich ohne Neustart ändern. Adapter und Aleph-Vollversion nutzen dieselbe Verbindung. Trenne sie vor dem Wechsel. Verwende je Benutzer eine eigene Hermes-Instanz. Beide Dienste teilen ein Netzwerk. Schlägt die Prüfung nach dem Neustart eines einzelnen Containers fehl, starte in Hostower den gesamten Adapter neu.

### Die Installation einer App schlägt mit „Dieser Host hat kein Docker Compose v2“ fehl

Der Host hat kein Docker, oder er hat Docker ohne das Plugin `docker compose`. Der Dialog zur App-Installation und die Seite **Container** prüfen das jetzt vorab und zeigen, falls etwas fehlt, einen Hinweis mit einer Schaltfläche **Docker installieren**.

- Die Schaltfläche erstellt eine Anfrage (L1; ist das Anmeldekonto nicht root und installiert mit sudo ohne Passwort, wird es gleich mit zur Gruppe docker hinzugefügt, dann ist sie L2, und Hostower verbindet sich danach automatisch neu). Bei der Genehmigung sehen Sie jeden Befehl, der für diesen konkreten Host zusammengestellt wurde; nichts wird ausgeführt, bevor Sie genehmigen.
- Debian, Ubuntu, Raspbian, die CentOS-Familie (Rocky, AlmaLinux, RHEL) und Fedora installieren aus den offiziellen Docker-Paketquellen; Alpine, Arch und openSUSE verwenden ihre eigenen Paketquellen. Es wird nie ein Skript heruntergeladen und ausgeführt (`curl … | sh`).
- Ist Docker vorhanden und fehlt nur Compose, wird nur das Compose-Plugin installiert.
- Das Konto muss root sein oder sudo ohne Passwort haben (siehe vorheriger Abschnitt); andernfalls gibt es keine Schaltfläche.
- Wird das System nicht erkannt, installieren Sie Docker manuell nach der offiziellen Docker-Dokumentation.

### Nach der Docker-Installation meldet die Seite „Container“ `permission denied … docker.sock`

Das Anmeldekonto ist nicht in der Gruppe `docker`.

**Hat das Konto sudo ohne Passwort, fügen Sie es im Panel hinzu**: Die Seite **Container** zeigt die Schaltfläche **[Zur Gruppe docker hinzufügen]**. Sie erstellt eine Anfrage (`sudo -n usermod -aG docker <Konto>`, L2, Freigabe im Web); nach der Ausführung verbindet Hostower sich automatisch neu mit dem Host, und die neue Gruppe gilt sofort. Die Gruppe docker entspricht root, aber ein solches Konto kann ohnehin alles als root ausführen, es kommen also keine Rechte hinzu. Wenn Sie Docker über das Panel installieren, wird ein solches Konto gleich mit zur Gruppe docker hinzugefügt und kann Docker sofort nutzen.

**Hat das Konto kein sudo ohne Passwort**, fügt Hostower es nicht hinzu: Das hieße, das Panel gibt sich selbst mehr Rechte, daher sollte das nur ein Mensch auf dem Host tun.

1. Auf dem Host, als root (Sie können den Befehl von der Seite **Container** kopieren):

   ```bash
   usermod -aG docker hostower
   ```

2. Klicken Sie zurück auf der Seite **Container** auf **Neu verbinden**.

Eine neue Gruppe wird erst nach einer erneuten Anmeldung wirksam. **Neu verbinden** schließt die Verbindung von Hostower zu diesem Host und meldet sich erneut an, ohne Hostower neu zu starten. Hinweis: Befehle, die in diesem Moment auf diesem Host laufen, werden unterbrochen.

Der `local`-Host im Host-Modus ist eine Ausnahme: Er läuft unter der Identität des Hostower-Prozesses selbst, daher müssen Sie Hostower neu starten.

### Warum heißen Container zum Beispiel `3x-ui-3x-ui-1`?

Das ist die Standardbenennung von Docker Compose (Projekt-Dienst-Index), die ältere Versionen erzeugt haben. Jetzt benennt eine App mit nur einem Dienst ihren Container nach der Instanz; eine App mit mehreren Diensten verwendet „Instanz-Dienst“.

Bei bereits installierten Apps bearbeiten Sie einmal deren Einstellungen oder aktualisieren sie unter **Installiert**, dann wird der Container mit dem neuen Namen neu erstellt; Datenverzeichnisse bleiben unberührt. Hat der Host bereits einen gleichnamigen Container, den nicht Hostower erstellt hat, meldet die Bereitstellung einen Namenskonflikt; kümmern Sie sich zuerst um diesen Container.

### Die App ist installiert – wo öffne ich sie? Wie lauten anfängliches Konto und Passwort?

Klicken Sie unter **Apps → Installiert** in der betreffenden Zeile auf die Schaltfläche **Erste Schritte**: Dort finden Sie die Zugriffsadresse (direkt anklickbar), Hinweise zum anfänglichen Konto und die nächsten Schritte. Sind Sie auf der Apps-Seite, wenn die Installation abgeschlossen ist, wechselt sie selbst zu **Installiert** und öffnet diese Anleitung; nachdem eine Installationsanfrage erfolgreich ausgeführt wurde, bietet die Detailseite der Anfrage denselben Einstieg.

- Bei Apps, deren anfängliches Passwort bei der Installation festgelegt werden kann (admin-Passwort von OpenList, Hauptschlüssel von LiteLLM, Datenbankpasswörter), ist das Passwort das bei der Installation gewählte App-Secret.
- Apps, bei denen Sie den Administrator beim ersten Öffnen selbst anlegen (Uptime Kuma, Portainer, Open WebUI, New API, n8n), haben kein anfängliches Konto; öffnen Sie sie nach der Installation möglichst bald und schließen Sie die Registrierung ab.
- Anfänglicher Benutzername und Passwort von 3x-ui werden beim ersten Start zufällig erzeugt und erscheinen nur ein einziges Mal im Container-Log: Klicken Sie in den ersten Schritten auf **Anfänglichen Benutzernamen und Passwort auslesen**, dann liest das Panel diese Zeile mit einer einzigen Nur-Lese-Abfrage aus. Nach einer Neuerstellung des Containers steht sie nicht mehr im Log; setzen Sie die Zugangsdaten dann mit dem dort angegebenen Befehl in einem Terminal auf dem Host neu.
- Lumibox hat kein Anfangspasswort: Beim ersten Start schreibt es ein einmaliges Einrichtungstoken ins Container-Log. Es gilt nur einmal und verfällt nach einem Neustart. Die Einstiegsanleitung liest es beim Öffnen sofort aus und zeigt es an; öffnen Sie Lumibox und geben Sie es auf der Seite zum Anlegen des Administrators ein. Wird nichts gefunden oder das Token abgelehnt, starten Sie die App unter **Installiert** neu und öffnen Sie die Anleitung erneut.
- Auch Aleph hat kein Anfangspasswort: Beim ersten Start schreibt es einen Einrichtungscode ins Container-Log. Die Einstiegsanleitung liest ihn beim Öffnen sofort aus und zeigt ihn an; geben Sie ihn auf der Seite zur Ersteinrichtung ein, legen Sie dann ein Passwort fest und verknüpfen Sie eine Authenticator-App. Bis die Einrichtung abgeschlossen ist, schreibt jeder Neustart einen neuen Code. Ohne **Öffentliche Adresse** akzeptiert es nur `127.0.0.1` und `localhost`; um es über eine Domain oder IP zu öffnen, tragen Sie zuerst unter **Einstellungen bearbeiten** die öffentliche Adresse ein. Um es unter mehreren Adressen zu öffnen (etwa direkt und über einen anderen Rechner weitergeleitet), tragen Sie die übrigen unter **Alternative Adressen** ein und legen für jede eine Reverse-Proxy-Site an: Sie müssen https verwenden und Subdomains der öffentlichen Adresse sein. Sie melden sich auf jeder Adresse einmal an; Passkeys gelten für alle. Wenn Sie für jemanden installieren, der keine Server verwaltet, stellen Sie **Hosts deaktivieren** auf on: Dieses Aleph zeigt keine Hosts an und kann sich nicht mit Hostower verbinden, Hermes und OpenClaw lassen sich aber weiterhin über Hostower einschalten. Ändern Sie die bei der Installation gewählte Verschlüsselungs-Passphrase später nicht, sonst lassen sich die gespeicherten Tokens und das Authenticator-Geheimnis nicht mehr entschlüsseln.
- Beim ersten Aufruf von Prowlarr kann jeder das Passwort setzen. Beschränken Sie den Zugriff bis dahin auf den lokalen Host. Bei der Installation und in den Einstellungen können Sie nach Host, Alias oder Containername suchen und mehrere Aleph-Instanzen markieren. Für weitere Hosts klicken Sie auf **Container auf anderen Hosts wählen**.
  - Auf demselben Host tritt Prowlarr jedem Instanznetz separat bei. Verwenden Sie `http://<Prowlarr-Instanzname>:9696`. Bei anderen Hosts speichert Hostower nur die Auswahl. Verwenden Sie einen erreichbaren HTTPS-Reverse-Proxy oder Adresse und Port im gemeinsamen WireGuard- oder Tailscale-Netz.
  - Speichern Sie Adresse und API-Schlüssel von Prowlarr (Settings → General) in jeder Aleph-Instanz unter **Einstellungen → Download-Suche**. Alle Clients teilen sich Indexer, Schlüssel und Suchverlauf. Beim Entfernen einer Zuordnung bleibt der Schlüssel gültig. Trennen Sie die Verbindung in Aleph. Um den Zugriff vollständig zu entziehen, wechseln Sie den Prowlarr-Schlüssel und aktualisieren die übrigen Clients.
- Der Benutzername von qBittorrent ist immer `admin`, das Passwort ist das bei der Installation gewählte **Passwort der Weboberfläche** und wird bei jedem Start neu gesetzt: Zum Ändern wählen Sie unter **Einstellungen bearbeiten** ein anderes App-Geheimnis; ein auf der eigenen Seite geändertes Passwort wird beim Neustart zurückgesetzt. Um es von Lumibox auf demselben Host zu nutzen, tragen Sie den Instanznamen von Lumibox im Installationsformular oder unter **Einstellungen bearbeiten** ein; qBittorrent tritt dann dessen Container-Netzwerk bei und teilt sich mit ihm den Ordner für Offline-Downloads (Datenbank und Schlüssel von Lumibox bleiben unsichtbar). Aktivieren Sie in Lumibox unter **Settings → Offline download** qBittorrent, geben Sie als Web UI URL `http://<qBittorrent-Instanzname>:8080` und danach Benutzername und Passwort ein. Dateien werden zuerst auf die Festplatte dieses Hosts geladen und dann übertragen; halten Sie genug Platz frei. Manche Hoster verbieten BitTorrent; prüfen Sie zuerst deren Bedingungen.
- Lässt sich qBittorrent mit Lumibox-Verbindung nicht installieren: Verlangt die Meldung Docker 26 und Docker Compose 2.26 oder neuer, aktualisieren Sie zuerst Docker (ältere Versionen würden das gesamte Daten-Volume von Lumibox einhängen, daher wird nichts installiert oder geändert). Die Meldung, dass es die App-Instanz nicht gibt (没有应用实例), bedeutet, dass der Instanzname falsch ist oder Lumibox nicht auf diesem Host installiert ist. Die Meldung, dass der gemeinsame Ordner noch fehlt (还没有要共用的目录), bedeutet, dass Lumibox zu alt ist: Aktualisieren Sie es und senden Sie die Anfrage erneut ab. Nach dem Wiederherstellen von Lumibox aus einem Backup starten Sie qBittorrent neu, damit beide wieder denselben Ordner verwenden. Um Lumibox samt Daten zu deinstallieren, deinstallieren Sie zuerst qBittorrent oder leeren Sie in dessen Einstellungen den Lumibox-Instanznamen: Solange qBittorrent das Volume von Lumibox einhängt, lässt es sich nicht löschen; Hostower hält dann an und nennt den Container, der es verwendet.
- qBittorrent öffnet den eingehenden BitTorrent-Port standardmäßig nicht; Downloads funktionieren auch so. Für schnellere Downloads setzen Sie unter **Einstellungen bearbeiten** **Eingehenden BitTorrent-Port öffnen** auf on und geben TCP und UDP für diesen Port in der Firewall (Sicherheitsgruppe) des Cloud-Anbieters frei.
- OpenClaw (Docker) und Hermes Agent (Docker) haben kein Konto und verwenden das bei der Installation gewählte Geheimnis: Bei OpenClaw tragen Sie das Gateway-Token in der Steueroberfläche unter Gateway secret ein; bei Hermes Agent wird der API-Schlüssel bei jedem API-Aufruf mitgeschickt; stellen Sie bei der Installation (oder später unter **Installiert** über die Einstellungen) **Weboberfläche** auf on, erhalten Sie seine eingebaute Weboberfläche: Benutzername `admin`, Passwort ist das **Passwort der Weboberfläche** (oder der API-Schlüssel, wenn keines gesetzt ist), **Panel öffnen** öffnet sie, und nach einem Neustart des Containers melden Sie sich erneut an. Die Steueroberfläche von OpenClaw akzeptiert standardmäßig nur lokale Adressen: Lauscht sie nur auf 127.0.0.1, öffnen Sie zuerst einen SSH-Tunnel und verwenden `http://localhost:<Port>`; um sie über eine Domain zu öffnen, nehmen Sie die Domain mit dem Befehl aus der Einstiegsanleitung in die erlaubten Ursprünge auf. Bei beiden muss nach der Installation ein Modell eingerichtet werden: Klicken Sie unter **Installiert** auf **API-Schlüssel und Modell einstellen**, wählen Sie einen Anbieter und tragen Sie einen API-Schlüssel ein; für ein Abo (zum Beispiel ChatGPT) klicken Sie auf **Mit Abo anmelden** und folgen den Hinweisen im Terminal. Der API-Schlüssel von Hermes Agent muss mindestens 16 Zeichen lang sein, sonst startet die API nicht.
- Hindsight erfordert keine eigene Anmeldung oder manuelle Schlüsseleingabe. Öffnen Sie unter **Installiert** für Hindsight **Mehr → Erinnerungen**. Wählen Sie **Person hinzufügen** und **Hermes verbinden**. Verbinden Sie die Container von Hermes Agent (Docker) aus dem Katalog einzeln nach Host. Die gewählte Instanz startet jeweils neu. Die Instanzen und Profile einer Person teilen sich Erinnerungen und Schlüssel. Verwenden Sie für jede Person eine eigene Hermes-Instanz, damit die Erinnerungen getrennt bleiben. Verbinden Sie Hosts über WireGuard oder Tailscale und halten Sie Hindsight vom öffentlichen Netz fern.
  - Nach dem Neuerstellen des Containers prüft Hostower das vorhandene Plugin. Fehlt das SDK im Offlinebetrieb, warten Sie, bis die offiziellen Plugin- und Paketquellen erreichbar sind. Wählen Sie unter **Erinnerungen** die Option **Neu verbinden** und genehmigen Sie bei Bedarf die Neuinstallation. Folgen Sie nach Wiederherstellung oder Umzug dem Hinweis **Reparieren** oder **Neu verbinden**.
  - **Erinnerungen** zeigt nur Anzahl und Zeitangaben. Host-Administratoren können alle Erinnerungen lesen. Schützen Sie die Sicherungen, denn sie enthalten die Schlüssel.

Lässt sich die Adresse nicht öffnen, prüfen Sie zuerst, ob die Listen-Adresse `127.0.0.1` ist (nur vom Host selbst aus erreichbar; richten Sie einen Reverse-Proxy ein oder ändern Sie sie unter **Einstellungen bearbeiten** auf `0.0.0.0`), und danach, ob Host-Firewall und Sicherheitsgruppe des Cloud-Anbieters diesen Port erlauben.

### **Panel öffnen** öffnet die falsche Adresse, oder die App lauscht nur auf `127.0.0.1`

Apps mit Web-Panel (OpenList, Lumibox, Aleph, Prowlarr, qBittorrent, 3x-ui, Uptime Kuma, Portainer, LiteLLM, Open WebUI, New API, n8n, OpenClaw (Docker)) haben in ihrer Zeile unter **Installiert** eine Schaltfläche **Panel öffnen**. Standardmäßig wird die Adresse aus der aktuellen Listen-Adresse und dem Port der Instanz gebildet; ändern Sie diese unter **Einstellungen bearbeiten**, folgt die Schaltfläche automatisch. Leitet eine von Hostower auf diesem Host angelegte Site als Reverse-Proxy auf den Port der App weiter und ist keine Panel-Adresse festgelegt, öffnet die Schaltfläche die Adresse der Site. Passt das nicht, klicken Sie auf das Link-Symbol daneben und legen eine **Panel-Adresse** fest (nur der Eigentümer kann sie ändern; sie wird nur in Hostower gespeichert, ändert nichts auf dem Host, und jede Änderung wird protokolliert):

- **Direkt auf dem Host**: Port oder Pfad wurden in der App selbst geändert (zum Beispiel Port und Panel-Pfad in den „Panel-Einstellungen“ von 3x-ui), was Hostower nicht sieht. Tragen Sie hier den neuen Port und Pfad ein.
- **Vollständige Adresse**: Die App liegt hinter einem Reverse-Proxy, wird über eine Domain erreicht oder lauscht nur auf `127.0.0.1`. Tragen Sie die Adresse ein, die der Browser öffnen soll, etwa `https://panel.example.com/xui/`. Sites auf der Netzwerkseite, die bereits auf diesen Port weiterleiten, werden angeboten und lassen sich mit einem Klick übernehmen.
- **Über einen SSH-Tunnel**: Wenn Sie den Port nicht nach außen öffnen möchten, zeigt die Seite einen Befehl `ssh -N -L lokaler-Port:127.0.0.1:App-Port benutzer@host`. Führen Sie ihn auf Ihrem eigenen Rechner aus; die Schaltfläche öffnet dann `http://localhost:lokaler-Port/pfad`.

Die Panel-Adresse darf keinen Benutzernamen, kein Passwort und nichts nach `?` oder `#` enthalten – im Link der Schaltfläche landen also nie Zugangsdaten.

### Wie lasse ich Programme auf einem Host über einen anderen ins Internet gehen (etwa als Ausgangs-Proxy für einen Cloud-Speicher)?

Installieren Sie unter **Apps → Katalog** den **SOCKS5-Proxy** auf dem Host, der als Ausgang dienen soll:

1. Als Lauschadresse die private Adresse dieses Hosts in WireGuard oder Tailscale wählen; dann erreichen ihn nur Hosts in diesem Netz. Nicht 0.0.0.0 wählen.
2. Den vorgegebenen Benutzernamen können Sie behalten; als Passwort ein App-Secret wählen. Es steht in der Proxy-URL, daher am besten nur Buchstaben und Ziffern.
3. Nach der Installation in seiner Zeile unter **Installiert** auf **Erste Schritte** klicken: Dort stehen die vollständige Proxy-URL, etwa `socks5h://proxy:passwort@192.0.2.10:1080`, und ein Befehl zum Prüfen der Verbindung.
4. Diese URL in das Programm eintragen, das den Proxy nutzen soll, etwa beim Ausgangs-Proxy in den Speichereinstellungen von Lumibox.

Der Proxy nutzt ein von Hostower selbst gebautes Image (`ghcr.io/tsienwan/hostower-socks5`): Er nimmt nur TCP-Verbindungen mit Benutzername und Passwort an und verweigert standardmäßig Verbindungen zu Loopback- oder privaten Adressen. Von Docker veröffentlichte Ports umgehen ufw, für eine Tunneladresse ist also keine zusätzliche Firewall-Regel nötig. Der gesamte Proxy-Verkehr zählt für den Ausgangs-Host; bei einem Host mit Traffic-Kontingent den Verbrauch im Blick behalten.

### Wie können KI-Agenten auf einem Host Geheimnisse nutzen, ohne dass sie in Dateien stehen?

Der App-Katalog enthält die Kommandozeilen von drei Geheimnisverwaltungen:

- **1Password CLI (`op`)** und **Bitwarden Secrets Manager CLI (`bws`)**: gedacht für KI-Agenten und Skripte. Nach der Installation unter **Installiert** auf **Zugriffstoken einstellen** klicken und das Token eines 1Password-Dienstkontos oder eines Bitwarden-Maschinenkontos eintragen (es wird als App-Geheimnis gespeichert und erst bei der Ausführung in eine nur für das Login-Konto lesbare Datei auf dem Host geschrieben). Danach liefert `op read "op://Tresor/Eintrag/Feld"` bzw. `bws secret get GEHEIMNIS-ID` auf diesem Host den Wert ohne Anmeldung; sagen Sie dem Agenten „Geheimnisse mit diesem Befehl holen, nie in Dateien schreiben oder ausgeben“.
- **Bitwarden CLI (`bw`)**: liest und bearbeitet Ihren eigenen Passwort-Tresor und funktioniert auch mit Vaultwarden. Er wird mit dem Master-Passwort entsperrt und passt daher für die eigene Nutzung im Terminal, nicht für unbeaufsichtigten Betrieb.

Jedes Programm, das auf diesem Host unter demselben Konto läuft, kann das Token verwenden und alles lesen, was es sehen darf. Geben Sie dem Dienstkonto (Maschinenkonto) nur die nötigen Tresore (Projekte) mit Lesezugriff und widerrufen Sie es in 1Password oder Bitwarden, wenn Sie es nicht mehr brauchen. `op` und `bws` werden als zip veröffentlicht; auf dem Host muss `unzip` vorhanden sein.

### Was bedeuten „Eingeschränkt“ und „Nicht erreichbar“ auf der Seite „Umgebung“?

**Umgebung** auf der Host-Seite und **Apps → Umgebung** senden von diesem Host aus eine Reihe rein lesender Anfragen und werten aus, wie die einzelnen Dienste antworten:

- **Region und Risikoprüfung der KI-Dienste**: welcher Region ChatGPT, Claude und Google (anhand der von YouTube erkannten Region) diesen Host zuordnen und ob diese Region zum üblichen Versorgungsgebiet gehört; ob die ChatGPT-Website eine Mensch-Prüfung verlangt und ob die Google-Suche die Adresse als ungewöhnlichen Traffic einstuft; ob der Standort laut IP-Datenbank mit der von den KI-Diensten erkannten Region übereinstimmt (bei einer Abweichung wird der Host oft so behandelt, als stünde er in einer nicht unterstützten Region).
- **Modell-APIs** (OpenAI, Anthropic, Google Gemini, xAI, DeepSeek): Die Anfrage wird ohne Schlüssel gesendet. Lautet die Antwort „Schlüssel fehlt“, ist die API **Verfügbar**; mit einem Schlüssel sind Aufrufe möglich. Wird die Anfrage wegen des Landes oder der Region des Ausgangs abgelehnt, ist sie **Eingeschränkt**; nehmen Sie einen Host in einer anderen Region oder leiten Sie über ein Gateway wie LiteLLM oder New API weiter.
- **Websites und Streaming** (Google, YouTube, Netflix, Disney+, TikTok, Facebook, X, die Web-Version von ChatGPT usw.): **Verfügbar**, wenn sich die Seite normal öffnen lässt; **Eingeschränkt**, wenn die Anfrage abgelehnt oder auf eine Seite „in Ihrer Region nicht verfügbar“ umgeleitet wird. Bei YouTube und Netflix wird außerdem angezeigt, in welcher Region Sie landen; Netflix wird anhand eines Titels beurteilt, der keine Eigenproduktion ist, und „Nur Originals abrufbar“ bedeutet, dass der Katalog dieser Region für diese Adresse nicht freigegeben ist.
- **Nicht erreichbar**: Innerhalb von 8 Sekunden kam keine Verbindung zustande; möglicherweise blockiert das Netzwerk sie, oder auf dem Host fehlt `curl`.
- **Unklar**: Die Verbindung kam zustande, aber die Antwort entspricht keinem der Fälle oben; eine Beurteilung ist nicht möglich.

Geprüft wird hier nur, wie die Dienste antworten; es wird bei keinem Konto angemeldet. Die Web-Versionen und Abo-Anmeldungen der Anbieter haben eigene Regeln für Regionen und Risikokontrolle; weder eine verfügbare API noch eine Website, die sich öffnen lässt, bedeutet, dass auch ein Konto funktioniert. Dieselbe Seite listet außerdem auf, welche KI-CLI-Tools auf dem Host installiert sind (Claude Code, Codex CLI, Gemini CLI usw.), sowie die Laufzeitumgebungen; die Versionen werden aus den Installationsverzeichnissen gelesen, die Programme werden nicht ausgeführt.

### Was sind Typ und Risikowert unter „Ausgangs-IP“? Wie zuverlässig sind sie?

Websites sehen die Ausgangsadresse des Hosts. Von ihrem Typ und davon, ob sie negativ aufgefallen ist, hängt ab, ob Sie eingeschränkt werden und wie oft Sie eine Mensch-Prüfung bestehen müssen:

- **Typ**: Rechenzentrum, Privatanschluss, Geschäftsanschluss, Mobilfunknetz usw. Ein VPS hat in der Regel eine Rechenzentrumsadresse; Streaming-Dienste zeigen dort oft nur Eigenproduktionen, und Abo-Anmeldungen bei KI-Diensten lösen leichter die Risikokontrolle aus.
- **Proxy-Markierung**: ob die Datenbank die Adresse als Proxy- oder VPN-Ausgang markiert hat.
- **Risikowert**: 0 bis 100; je höher, desto mehr Missbrauch ist für diese Adresse oder ihren Netzbereich verzeichnet. Unter 33 gilt als niedrig, über 66 als hoch.
- Außerdem werden der Betreiber (ASN), der Standort und die Nutzung von Cloudflare WARP angezeigt.
- IPv4 und IPv6 werden getrennt geprüft und getrennt angezeigt: Auf Hosts mit IPv6 bevorzugen viele Websites IPv6, und die beiden Ausgänge können sich in Zugehörigkeit und Reputation unterscheiden.

Diese Angaben ermittelt der Host selbst, indem er seine eigene Ausgangsadresse bei einer öffentlichen IP-Datenbank (proxycheck.io) abfragt. Sie dienen nur zur Orientierung: Verschiedene Datenbanken können zu unterschiedlichen Ergebnissen kommen, und die Risikokontrolle der Websites richtet sich nicht allein danach. Lässt sich nichts ermitteln, wird „Nicht gefunden“ angezeigt; die übrigen Prüfungen sind davon nicht betroffen.

### Was ist „Assistenten“? Können die Assistenten meine Hosts unkontrolliert verändern?

Unter „Chats“ auf der Seite „Assistenten“ übergeben Sie Claude Code, Codex CLI, Antigravity CLI, OpenClaw oder Hermes Agent auf Ihren Hosts Arbeit wie in einem Chat: Schreiben Sie, was zu tun ist (zum Beispiel „nginx-Konfiguration und die letzten Fehlerlogs prüfen“); die Antwort erscheint im selben Chat, und Sie können direkt weiterschreiben. Dieselbe Aufgabe können Sie auch an Assistenten auf mehreren Hosts geben; jeder arbeitet nur auf seinem eigenen Host. Die Antworten stehen nebeneinander, und Sie können einen der Assistenten alles zusammenfassen lassen.

- Jede Nachricht ist eine Anfrage und wird wie üblich eingestuft und protokolliert: L1 startet standardmäßig direkt nach dem Senden, L2 läuft erst, wenn Sie im Chat auf „Genehmigen“ klicken und Ihre Identität bestätigen. Den tatsächlichen Befehl, die vollständige Ausgabe und die Risikostufe sehen Sie über „Details“ in der Reihe kleiner Symbole unter der Antwort (am Computer erscheinen sie bei älteren Antworten erst, wenn Sie mit der Maus darauf zeigen).
- Wie der Assistent vorgegangen ist, zeigt die Zeile „Gedankengang · Werkzeugaufrufe“ über einer Antwort, wenn Sie sie aufklappen: Gedanken, Zwischenbemerkungen und jedes verwendete Werkzeug der Reihe nach; klappen Sie ein Werkzeug auf, sehen Sie Parameter und Ergebnis. Während er arbeitet, steht in dieser Zeile, was er gerade tut. Standardmäßig ist sie zugeklappt. Wie viel zu sehen ist, hängt vom Assistenten ab: Claude Code und Codex liefern eine Zusammenfassung ihrer Gedanken, die bei kurzem Nachdenken fehlen kann; die Gedanken von Hermes Agent erscheinen erst, wenn er fertig ist; Antigravity zeigt nur Werkzeuge; OpenClaw nennt nur, welche es verwendet hat.
- Während einer Antwort können Sie rechts neben dem Eingabefeld auf „Stoppen“ klicken, egal ob der Assistent auf das Modell wartet, schreibt oder einen Befehl ausführt. Eine Container-Edition endet innerhalb weniger Sekunden samt dem laufenden Befehl und verbraucht kein weiteres Modellkontingent; ebenso, wenn eine Anfrage ihr Zeitlimit überschreitet oder Sie alle Ausführungen pausieren. Bereits Erledigtes wird nicht rückgängig gemacht. Sie können sofort weiterschreiben; er weiß, dass die letzte Antwort unvollständig war. Ein direkt auf dem Host installierter Assistent stoppt ebenfalls sofort, einzelne von ihm separat gestartete Befehle können aber bis zu ihrem Ende laufen. Ist das OpenSSH des Hosts älter als 7.9 (etwa das von CentOS 7 oder Ubuntu 18.04), stoppt der Assistent erst bei seiner nächsten Ausgabe.
- Die Liste ist nach Gesprächspartnern geordnet: eine Zeile je Assistent. Öffnen Sie sie, um dort weiterzumachen, wo Sie waren, oder beginnen Sie für etwas anderes ein neues Thema. Für mehrere zusammen wählen Sie „+“ und dann „Neuer Gruppenchat“: Alle antworten auf das, was Sie schreiben; mit `@` und einem Namen antwortet nur dieser. Die Gruppe kann einen Namen bekommen, den Sie später oben rechts unter „Mehr → Gruppenname und Mitglieder“ ändern; ohne Namen stehen dort die Mitglieder.
- Chats werden im Panel gespeichert und sind nur für Sie sichtbar; sie sind auch nach dem Neuladen oder auf einem anderen Gerät noch da. Beim Weiterschreiben wird der bisherige Verlauf an den Assistenten mitgegeben (bei langen Chats nur der letzte Teil). Das Löschen eines Chats entfernt nur den Verlauf; Anfragen und Audit bleiben erhalten.
- Unter dem Eingabefeld können Sie Modell und Denkaufwand wählen. Die Wahl gilt nur für die folgenden Nachrichten in diesem Chat und ändert die Einstellungen des Assistenten nicht; ohne Auswahl gilt seine eigene Einstellung. Ihre letzte Wahl je Assistententyp merkt sich dieser Browser. Welche Modelle und Stufen zur Wahl stehen, meldet der Assistent selbst. Sie werden beim ersten Öffnen gelesen (eine reine Leseabfrage, wie üblich genehmigt und protokolliert) und erneut nach einem halben Tag, nach einer Änderung seiner Konfiguration im Panel oder wenn er zuletzt nicht angemeldet war; oben rechts können Sie sie auch selbst neu lesen. Die Modelle sind nach Anbieter gruppiert, mit der Art der Verbindung: API-Schlüssel oder Abo-Anmeldung. Anbieter mit abgelaufener Anmeldung lassen sich erst nach erneuter Anmeldung und Aktualisierung wählen. Neben jedem Modell stehen die unterstützten Stufen, andere werden nicht angeboten. Claude Code kann seine Modelle nicht auflisten, daher sehen Sie die aktuell von Anthropic angebotenen; enthält Ihr Tarif eines nicht, steht der Fehler von Claude Code in der Antwort. Fragen Sie mehrere Assistenten derselben Art, werden nur Modelle gezeigt, die alle nutzen können; bei verschiedenen Arten nutzt jeder sein eigenes Modell.
- Nennt eine Antwort einen Dateipfad, erscheinen Bilder direkt unter der Antwort; PDF-, Word-, Excel-, PowerPoint-, CSV- und Markdown-Dateien werden als Karten angezeigt, die Sie auf der Seite öffnen oder herunterladen können. Dateien einer Container-Edition kommen aus deren Container. Sie werden jedes Mal frisch vom Host geholt, höchstens 20 MB je Datei, und jeder Zugriff wird im Audit vermerkt; eine Datei, die der Assistent inzwischen aufgeräumt hat, wird als nicht vorhanden gemeldet, laden Sie also herunter, was Sie behalten möchten. Erkannt werden nur Pfade, die in der Antwort stehen, und private Schlüssel und Zugangsdaten bleiben weiterhin nicht lesbar.
- „Mehr → In diesem Chat suchen“ oben rechts durchsucht den offenen Chat, das Suchfeld oben links alle. Die „Bibliothek“ sammelt die Bilder und Dokumente, die Sie von einem Assistenten bekommen haben, jeweils mit Zeitpunkt, und öffnet sie direkt dort.
- Standardmäßig nur lesend: Der Assistent kann nur schauen, nichts ändern, und Aufforderungen, Befehle auszuführen, werden abgelehnt. Auch mit der Berechtigung „Darf ändern“ werden nur Änderungen innerhalb des Arbeitsverzeichnisses freigegeben (acceptEdits bei Claude Code, die Sandbox workspace-write bei Codex, accept-edits bei Antigravity CLI). Nur lesend bedeutet bei Antigravity CLI dessen plan-Modus: Laut Dokumentation untersucht es mit rein lesenden Werkzeugen und schlägt einen Plan vor; das ist seine eigene Konvention, keine erzwungene Sandbox. OpenClaw hat keine eigene Berechtigungsabfrage und wird deshalb über Einstellungen eingeschränkt, die nur für diesen Lauf gelten: Die Befehlsausführung wird als Ganzes abgeschaltet, die Datei-Werkzeuge werden auf das Arbeitsverzeichnis beschränkt, und standardmäßig sind auch die schreibenden Datei-Werkzeuge abgeschaltet. Hermes Agent hat keinen Nur-Lese-Modus (seine Datei-Werkzeuge lesen und schreiben ohne Unterschied und lassen sich nicht auf das Arbeitsverzeichnis beschränken): Es bekommt Werkzeuge zum Lesen und Schreiben von Dateien und für Online-Abfragen, kein Terminal, und solche Aufgaben erfordern immer eine L2-Genehmigung.
- Die Seite bietet keinen Schalter, um Berechtigungsabfragen oder die Sandbox zu überspringen; solche Befehle, von Hand eingegeben (zum Beispiel `--dangerously-skip-permissions` oder `--yolo`), werden als Hochrisiko (L2) eingestuft.
- Der Assistent muss vorher im App-Katalog installiert und eingerichtet sein (API-Schlüssel oder Abo-Anmeldung). Hosts, auf denen er fehlt, werden angezeigt.

Die Kollaborationskarte oben auf der Seite zeigt live, was der Tower an welchen Host sendet (Farben unterscheiden Agent-Aufgaben, Dateiverteilung, App-Installation und andere Befehle), welcher Assistent gerade nachdenkt und über welche LiteLLM- bzw. New-API-Instanz die Assistenten Modelle aufrufen. Ist in den Systemeinstellungen „Bewegung reduzieren“ aktiviert, halten die Animationen der Karte an.

### Wie funktionieren Haupt-Agent und Assistenten-Team? Übernimmt das Panel das Gedächtnis der Assistenten?

Erstellen Sie auf der Seite „Assistenten“ einen Bot; gibt es noch keinen Haupt-Agent, übernimmt er diese Rolle standardmäßig. Name, Beschreibung und Anweisungen schreiben Sie selbst und können sie jederzeit ändern; sagen Sie ihm einfach, was zu tun ist. Soll ein vorhandener die Rolle übernehmen, klicken Sie oben rechts in „Team“ auf „Haupt-Agent“ und wählen einen Bot oder einen Assistenten auf einem Ihrer Hosts; für einen außerhalb der verwalteten Hosts (etwa auf Ihrem eigenen Rechner) wählen Sie sein MCP-Token.

Unter „Team“ auf der Seite „Assistenten“ legen Sie für jeden Assistenten auf Ihren Hosts eine Karte an: Name, Aufgabe, Rolle (Allgemein, Entwicklung, Prüfung, Fragen; die letzten beiden sind immer nur lesend), Arbeitsverzeichnis und dauerhafte Anweisungen. Danach entscheidet der Haupt-Agent, wem er welche Aufgabe gibt.

- Der Haupt-Agent hat vier zusätzliche MCP-Werkzeuge: Assistenten auflisten, eine Host-Übersicht ansehen (Ressourcen, installierte Apps und Ports, Netzwerk; keine Zugangsdaten oder Dateiinhalte), eine Aufgabe an einen Assistenten übergeben und übergebene Aufgaben abfragen. Passt kein Assistent, erledigt er die Arbeit selbst.
- Eine übergebene Aufgabe ist die gleiche Art von Befehl wie eine Nachricht unter „Chats“ auf der Seite: wie üblich eingestuft und protokolliert; ob sie auf Ihre Freigabe wartet, hängt von der Stufe des Haupt-Agents ab. Sie bekommt nie mehr Rechte, als die Rolle des Ziel-Assistenten erlaubt. Höchstens 3 gleichzeitig und 20 pro Stunde.
- Wenn Sie den Haupt-Agent wechseln, verliert der alte diese Werkzeuge sofort; der Verlauf gehört zur Position „Haupt-Agent“, der neue sieht also frühere Aufgaben und Ergebnisse. Das Widerrufen seines Tokens entfernt den Haupt-Agent ebenfalls. Beim Wechsel zu einem Bot verbindet das Panel ihn zuerst mit Hostower (eine normale Anfrage, etwa eine halbe Minute) und wechselt erst danach; schlägt das fehl, bleibt alles beim Alten.
- Das Gedächtnis bleibt bei jedem Assistenten (zum Beispiel `~/.claude/CLAUDE.md` bei Claude Code, `~/.codex/AGENTS.md` bei Codex). „Gedächtnis“ auf einer Karte zeigt diese Dateien nur lesend an; das Panel kopiert oder vereint sie nicht. Lassen Sie beim Wechsel den alten Assistenten eine Übergabe schreiben, prüfen Sie sie und geben Sie sie dem neuen, der sie mit seiner eigenen Gedächtnisfunktion speichert; Zugangsdaten und Gespräche werden nicht übertragen.
- Bei einem neuen Chat unter „Chats“ wählen Sie zuerst, an wen es geht, und schreiben dann, was zu tun ist. Standardmäßig geht die Aufgabe an den Haupt-Agent: Er erledigt sie selbst oder verteilt sie mit den oben genannten Werkzeugen an passende Assistenten und fasst alles in einer Antwort zusammen. Wählen Sie einzelne Assistenten, um nur sie zu beauftragen (Mehrfachauswahl möglich; registrierte Assistenten erscheinen mit dem Namen ihrer Karte). Auch der Haupt-Agent lässt sich zusammen mit anderen wählen; dann erledigt jeder dieselbe Aufgabe für sich. Das Arbeitsverzeichnis ist standardmäßig das der Karte.
- Ist ein Bot der Haupt-Agent, gibt ihm das Panel ein eigenes MCP-Token und zieht es beim Wechsel wieder ein. Ein Assistent auf einem Host muss zuerst mit Hostower verbunden sein („Mit Hostower verbinden“ unter „Apps → Installiert“). Machen Sie die Container-Version von Hermes selbst zum Haupt-Agent, starten Sie sie danach einmal neu, damit sie die Werkzeuge zum Verteilen von Aufgaben sieht; bei Bots ist das nicht nötig. Einen Haupt-Agent außerhalb der verwalteten Hosts können Sie nur dort anweisen, wo er läuft.
- Solange kein Haupt-Agent festgelegt ist, fordert „Chats“ Sie auf, zuerst einen zu wählen. Ist die Container-Version von Hermes installiert, führt das Panel Sie durch das Erstellen eines Bots; sonst empfiehlt es einen vorhandenen Assistenten: zuerst bereits mit MCP verbundene, dann nach Art des Assistenten und freier CPU- und Speicherkapazität des Hosts. Die Empfehlung ist nur ein Vorschlag; das Festlegen erfordert weiterhin die Vor-Ort-Verifizierung durch den Eigentümer.
- Die Container-Editionen von Hermes Agent und OpenClaw können ebenfalls Aufgaben übernehmen: Sie laufen per `docker exec` in ihrem Container, erreichen keine Dateien des Hosts und brauchen kein Arbeitsverzeichnis.
- Die Zugänge für KI, Chat und MCP können weder den Haupt-Agent festlegen noch Karten oder Stufen ändern; das kann nur der Eigentümer auf der Webseite nach einer Bestätigung vor Ort.

### Kann ich in einem Hermes mehrere Bots mit eigenen Aufgaben anlegen?

Ja. Klicken Sie unter **Assistenten → Team** auf **Neuer Bot**: Geben Sie ihm einen Namen, wählen Sie sein Aussehen und beschreiben Sie, wie er ist, worum er sich kümmert und wobei er Sie zuerst fragen soll. Einer kann Beiträge für soziale Medien schreiben, ein anderer die Aktien im Blick behalten, die Sie verfolgen, ein weiterer im Alltag helfen. Das Panel bringt keine fertigen Bots mit; Sie legen an, was Sie brauchen. Die Anweisungen dürfen leer bleiben: Sagen Sie es ihm einfach im Chat, er merkt es sich.

- Jeder Bot hat eigene Anweisungen, ein eigenes Gedächtnis, eigene Chats und Fähigkeiten, und Sie sprechen unter **Chats** einzeln mit ihm. Modell und Denkaufwand lassen sich je Bot wählen; sonst gilt, was Hermes verwendet.
- Gibt es einen Haupt-Agent, sieht er Namen und Beschreibung der Bots, gibt ihnen passende Aufgaben und fasst die Ergebnisse für Sie zusammen. Auch ein Bot kann Haupt-Agent sein; andere Bots im selben Hermes können sein Token lesen, zum Trennen installieren Sie ein zweites Hermes. Der Haupt-Agent lässt sich nicht direkt löschen: Legen Sie zuerst einen anderen fest.
- Sobald es Bots gibt, belegt Hermes selbst keine eigene Zeile mehr in der Chat-Liste, solange Sie nicht mit ihm gechattet haben. Um direkt mit ihm zu sprechen, suchen Sie in der Chat-Liste nach seinem Namen.
- Bots im selben Hermes kennen einander. Geht es um etwas, das ein anderer betreut, fragt der Bot von sich aus nach und nennt Ihnen das Ergebnis; in der Zeile über der Antwort steht, wen er gefragt hat. Das bleibt im Container dieses Hermes, braucht keine Genehmigung und erreicht den Host nicht, nutzt das Modell aber je Rückfrage einmal mehr. Assistenten auf anderen Hosts oder in einem anderen Hermes bekommen ihre Aufgaben vom Haupt-Agent.
- Ein Bot kann geplante Aufgaben übernehmen: Öffnen Sie in seinem Chat **Mehr → Geplante Aufgaben** und schreiben Sie, was wann zu tun ist; das Ergebnis kommt wie eine Nachricht in den Chat. Beim Speichern bestätigen Sie Ihre Identität, und das Speichern gilt als Genehmigung; nach einer Änderung bestätigen Sie erneut. Wird der Bot gelöscht, laufen seine geplanten Aufgaben nicht mehr.
- Anlegen und Ändern sind gewöhnliche Anfragen (L1); das Anlegen dauert meist weniger als zwanzig Sekunden. Beim Löschen gehen Gedächtnis, Chats und Fähigkeiten endgültig verloren, deshalb wird es als riskante Aktion (L2) genehmigt. Im Panel kann all das nur der Eigentümer, nach Bestätigung vor Ort. Eine App, die Sie verbunden haben (etwa Aleph), kann Bots ebenfalls anlegen und ändern; ob das auf Ihre Genehmigung wartet, hängt von ihrem Freigabemodus ab. Löschen kann sie keine.
- Die Bots leben in der Container-Edition von Hermes Agent und erreichen keine Dateien des Hosts; die Skript-Edition wird nicht unterstützt. Bots im selben Hermes legen ihre Daten getrennt ab, sind aber nicht voneinander isoliert; für eine echte Trennung installieren Sie ein weiteres Hermes. Sie nutzen Anmeldung, API-Schlüssel und Kontingent dieses Hermes und teilen sich das Kontingent.
- Ändern Sie die Einstellungen dieses Hermes im Panel, ziehen seine Bots mit. Wechseln Sie das Modell von Hermes in einem Terminal, übernehmen Bots ohne eigenes Modell es erst, wenn Sie ihre Einstellungen öffnen und noch einmal speichern.
- Hier erscheinen nur Bots, die im Panel angelegt wurden. Profile, die Sie selbst mit `hermes profile` erstellt haben, werden nicht aufgeführt und nicht verändert.

### Kann automatisch ein anderes Modell einspringen, wenn eines gedrosselt oder das Kontingent aufgebraucht ist?

Bei Hermes Agent ja. Geben Sie ihm einige Ersatzmodelle (höchstens 3). Ist das Standardmodell gedrosselt, gestört, nicht erreichbar oder abgemeldet, ist das Kontingent aufgebraucht oder gibt es das Modell nicht mehr, wechselt Hermes von selbst zum nächsten Modell in der Liste; die nächste Nachricht versucht zuerst wieder das Standardmodell.

- Für Hermes selbst: Öffnen Sie unter **Apps → Installiert** in der Zeile **Weitere Aktionen → API-Schlüssel und Modell einstellen**, wählen Sie unter **Ersatzmodelle** aus und bringen Sie sie in die gewünschte Reihenfolge. Bots ohne eigene Auswahl ändern sich mit.
- Für einen einzelnen Bot: Öffnen Sie seine Einstellungen (beim Anlegen geht es auch). Unter **Ersatzmodelle** gibt es drei Möglichkeiten: Wie Hermes, Selbst wählen, Keine. Jeder Bot hat seine eigenen; sie beeinflussen einander nicht.
- Zur Wahl stehen nur Modelle, die dieses Hermes gerade nutzen kann, und nicht das Standardmodell selbst. Am besten nehmen Sie einen anderen Anbieter: Kommt der Ersatz vom selben Anbieter, fallen bei einer Störung dort womöglich beide aus. Die Seite weist darauf hin, verhindert es aber nicht.
- Sie erfahren davon: Unter der Antwort steht, welches Ersatzmodell geantwortet hat und warum das gewählte nicht zum Zug kam (gedrosselt, Fehler, nicht erreichbar usw.; hat Hermes keinen Grund festgehalten, steht dort nur das Modell). Einen Fehler sehen Sie erst, wenn auch die Ersatzmodelle ausfallen.
- Mit `hermes fallback add` im Terminal hinzugefügte Modelle werden erkannt: Lesen Sie die verfügbaren Modelle neu, dann erscheinen sie. Einträge, die Sie nicht anfassen, bleiben unverändert; Adresse, Schlüssel und andere Einstellungen gehen nicht verloren und werden im Panel nie angezeigt. Modelle mit Leerzeichen, chinesischen Zeichen oder Ähnlichem im Namen lassen sich im Panel nicht ändern; dort steht nur, wie viele es sind, und auch sie bleiben unverändert.
- Ändern kann das nur der Eigentümer, nach Bestätigung vor Ort. Es ist eine gewöhnliche Anfrage (L1); in der Anfrage und im Audit-Protokoll steht, worauf geändert wurde. Eine App, die Sie verbunden haben (etwa Aleph), kann die Ersatzmodelle eines Bots ebenfalls ändern; ob das auf Ihre Genehmigung wartet, hängt von ihrem Freigabemodus ab. Die Liste von Hermes selbst lässt sich nur hier ändern. MCP und Chatbots können beides nicht ändern.

### Die Installation von Hermes Agent schlägt fehl und meldet, dass libatomic fehlt?

Das mit Hermes Agent mitgelieferte Node.js braucht die Laufzeitbibliothek `libatomic` des Systems, die in minimalen Systemabbildern oft fehlt. Das Installationsskript versucht, sie mit sudo zu installieren; hat das Anmeldekonto kein passwortloses sudo, schlägt das fehl und damit auch die Installation – am Anfang der Ausgabe steht ein Hinweis von Hostower. Installieren Sie die Bibliothek als root (`apt-get install -y libatomic1` unter Debian und Ubuntu) und starten Sie die Installation im App-Katalog erneut.

Installiert wird mit dem Installationsskript des Upstream-Projekts (auf die Katalogversion festgelegt und vor der Ausführung geprüft); es bringt eigenes Python und Node.js mit, belegt etwa 2,6 GB, und die erste Installation dauert einige Minuten. Beim Deinstallieren bleiben Konfiguration und Daten in `~/.hermes` erhalten.

### Wie verbinde ich Claude Code oder Codex per MCP mit Hostower? Kann die KI ihre eigenen Anfragen genehmigen?

Vom Panel installierte Hermes Agent, OpenClaw (Skript- und Container-Ausgabe), Claude Code und Codex brauchen keine Handarbeit: Unter **Apps → Installiert** bei der Instanz **Weitere Aktionen → Mit Hostower verbinden** öffnen, die Gültigkeit des Tokens wählen, Identität bestätigen und absenden. Das Panel stellt ein Token mit dem Namen `Host.Instanz` aus (es wird nicht angezeigt und im Anmeldedatenspeicher des Panels abgelegt) und stellt eine gewöhnliche Anfrage: Sie schreibt die Zugriffsadresse in die Konfiguration des Assistenten, das Token über die Standardeingabe in eine Datei, die nur das Login-Konto lesen kann, und testet die Verbindung einmal. Die Anfrage wird wie üblich eingestuft und wartet auf Ihre Freigabe; Befehle und Audit-Log enthalten nur einen Verweis auf das Token. Im selben Dialog lässt sich neu verbinden (neues Token) oder trennen (Token sofort widerrufen, dann eine Anfrage, die die Konfiguration entfernt). Bei Claude Code landet der Eintrag in der Benutzerkonfiguration `~/.claude.json`; Container-Ausgaben werden nach dem Verbinden oder Trennen einmal neu gestartet. Selbst installierte Assistenten richten Sie wie unten beschrieben ein.

1. Stellen Sie unter „Einstellungen → Sicherheit → MCP-Zugang“ ein Token aus (eines pro Assistent; sein Name erscheint in Anfragen und im Audit). Das Token wird nur einmal angezeigt – speichern Sie es.
2. Hinterlegen Sie es im Assistenten. Die Einstellungsseite zeigt fertige Beispiele mit Ihrer Adresse:
   - Claude Code: `claude mcp add --transport http hostower https://hostower.example.com/mcp --header "Authorization: Bearer <Token>"`
   - Codex: in `~/.codex/config.toml` ergänzen
     ```toml
     [mcp_servers.hostower]
     url = "https://hostower.example.com/mcp"
     bearer_token_env_var = "HOSTOWER_MCP_TOKEN"
     ```

     und vor dem Start von Codex das Token in die Umgebungsvariable `HOSTOWER_MCP_TOKEN` legen.
   - OpenClaw: `openclaw mcp set hostower '{"url":"https://hostower.example.com/mcp","transport":"streamable-http","headers":{"Authorization":"Bearer ${HOSTOWER_MCP_TOKEN}"}}'` ausführen und `HOSTOWER_MCP_TOKEN=<Token>` in `~/.openclaw/.env` eintragen.
   - Hermes Agent: in `~/.hermes/config.yaml` ergänzen
     ```yaml
     mcp_servers:
       hostower:
         url: "https://hostower.example.com/mcp"
         headers:
           Authorization: "Bearer ${HOSTOWER_MCP_TOKEN}"
     ```

     und `HOSTOWER_MCP_TOKEN=<Token>` in `~/.hermes/.env` eintragen.
3. Danach können Sie den Assistenten einfach bitten: „Sieh dir die Festplatte von web-1 an“ oder „Starte nginx auf web-1 neu“.

Befehle des Assistenten werden wie gewohnt eingestuft: reine Lesebefehle (L0) laufen sofort, das Ergebnis geht an den Assistenten zurück; alles andere wird zu einer Anfrage, die unter „Genehmigungen“ auf Sie wartet, während der Assistent mit `get_request` auf das Ergebnis wartet; Steht ein Host auf „Automatisch“ oder „Vollzugriff“, läuft L1 (und bei „Vollzugriff“ auch L2) per Richtlinie direkt, ohne Ihre Genehmigung (einstellbar unter „Einstellungen → Sicherheit → Freigabemodi der Hosts“); L3 kann nur der Eigentümer genehmigen, nach Bestätigung auf der Webseite. Der Assistent hat keine Werkzeuge zum Genehmigen, Öffnen von Terminals, Lesen oder Schreiben von Dateien oder Ändern von Einstellungen und sieht keine Anfragen anderer. In den Anfragedetails und im Audit ist der Auslöser der Token-Name und der Zugang `mcp`.

- Der Assistent muss dort laufen, wo er die Adresse von Hostower erreicht: Ist das Panel nur lokal oder im internen Netz erreichbar, muss es der Assistent auch sein.
- Das Zertifikat der Zugriffsadresse muss für den Assistenten vertrauenswürdig sein. Ein selbstsigniertes Zertifikat, das Sie im Browser weggeklickt haben (zum Beispiel Caddys `tls internal` oder ein nur für eine IP ausgestelltes Zertifikat), lehnt der Assistent ab; das zeigt sich als Verbindungs- oder Initialisierungsfehler. Geben Sie der Zugriffsadresse eine Domain mit einem echten Zertifikat (Caddy holt es für eine Domain automatisch), oder leiten Sie den Lausch-Port von Hostower per SSH-Tunnel auf Ihren Rechner, etwa `ssh -N -L 9443:127.0.0.1:9443 <benutzer>@<server>`, und verbinden Sie den Assistenten mit `http://127.0.0.1:9443/mcp`.
- Codex liest die Token-Umgebungsvariable nur beim Start. In der Desktop-App setzen Sie `HOSTOWER_MCP_TOKEN` als Benutzer-Umgebungsvariable, beenden Codex vollständig und öffnen es neu; eine nur in einem Terminal vorübergehend gesetzte Variable sieht es nicht.
- Widerrufen Sie das Token an derselben Stelle, wenn Sie es nicht mehr brauchen; „Alle Sitzungen widerrufen“ unter „Sicherheit“ widerruft auch alle MCP-Tokens.
- Die Ausgabe von Lesebefehlen läuft über den KI-Anbieter (was wie Zugangsdaten aussieht, wird vorher maskiert). Wenn Sie das nicht möchten, stellen Sie kein Token aus. Was ein geleaktes Token kann und nicht kann, steht im [Bedrohungsmodell](threat-model.md#mcp-入口) (auf Chinesisch).

### Kann ich diese Chats in einer anderen App sehen und dort weiterschreiben?

Ja. Stellen Sie unter „Einstellungen → Sicherheit → Chat-Zugang“ ein Token aus (vorher bestätigen Sie Ihre Identität) und tragen Sie es zusammen mit der Adresse des Panels in der App ein. Beispiel Aleph: Danach erscheinen die Chats aus „Assistenten“ in dessen Chatliste, und Sie können auf beiden Seiten weiterschreiben. Gespeichert werden die Chats nur im Panel.

- Die App kann Assistenten (die unter „Team“ eingetragenen und die aus dem App-Katalog installierten Containerversionen) und deren verfügbare Modelle auflisten, Ihre Chats lesen, Nachrichten senden, in Antworten genannte Dateien abrufen und selbst gesendete Nachrichten stoppen. Sie kann keine Anfragen genehmigen oder ablehnen, keine Terminals öffnen, die Ausführung nicht pausieren oder fortsetzen und weder Einstellungen noch Zugangsdaten oder Modi ändern; Anfragen außerhalb der Chats sieht sie nicht. In Hermes angelegte Bots werden ebenfalls aufgeführt und lassen sich einzeln ansprechen, sofern die Version dieser App das unterstützt.
- Sie kann außerdem Ihre Chats und Gruppen umbenennen, Bots in Hermes anlegen (höchstens 10 pro Stunde) und vorhandene ändern (höchstens 30-mal pro Stunde): Name, Avatar, Beschreibung, Vorgaben, Standardmodell und Ersatzmodelle. Ob das auf Ihre Genehmigung wartet, hängt vom Modus dieses Namens ab (ist keiner eigens gesetzt, vom Modus des Hosts); vorher ändert sich nichts, und alles wird protokolliert. Bots löschen, den Haupt-Agenten wechseln und Chats löschen geht nur hier.
- Nachrichten von dort gelten als von einer KI gestellt, mit dem Namen des Tokens als Anforderer, und werden wie üblich eingestuft und protokolliert: L1 genehmigen Sie standardmäßig auf der Webseite. Wenn Sie das nicht jedes Mal tun möchten, stellen Sie diesen Namen unter „Freigabemodi der Assistenten“ auf „Automatisch“. Im Chat steht, aus welcher App eine Nachricht kam.
- Verwenden Sie pro App ein eigenes Token. Ein Token wird nur einmal angezeigt und läuft ab; widerrufen Sie es an derselben Stelle, wenn Sie es nicht mehr brauchen. „Alle Sitzungen widerrufen“ widerruft es ebenfalls.

### Eine andere App braucht die API von Hermes Agent. Kann Hostower sie mit einem Klick einschalten?

Ja, sowohl für die Container-Ausgabe als auch für die Kommandozeilen-Edition (per Skript installiert). Wenn eine andere App (etwa Ihr eigenes persönliches Portal) sie aufrufen soll, kann diese App die Seite `/link/agent?kind=hermes&from=<ihre Adresse>` von Hostower öffnen:

1. Die Seite zeigt zuerst, welche Adresse anfragt. Erst nachdem Sie auf „Zulassen“ geklickt haben, nimmt sie den API-Schlüssel an, den diese App in Ihrem Browser erzeugt hat. Der Schlüssel kommt per Nachricht zwischen Fenstern im Browser; er landet weder in einer URL noch auf dem Server dieser App.
2. Sie wählen die Instanz und die Lauschadresse (eine Tunneladresse, wenn die App auf einem anderen Host läuft; die Kommandozeilen-Edition braucht zusätzlich einen Port, standardmäßig 8642) und senden ab. Das Panel speichert den Schlüssel als App-Geheimnis der Instanz und reicht dann eine gewöhnliche Anfrage ein:
   - Container-Ausgabe: ersetzt den bei der Installation gewählten API-Schlüssel und erstellt den Container mit der neuen Lauschadresse neu. Hat die Weboberfläche kein eigenes Passwort, ändert sich auch ihr Anmeldepasswort; die Seite weist darauf hin.
   - Kommandozeilen-Edition: schreibt API-Server-Schalter, Lauschadresse, Port und Schlüssel in `~/.hermes/.env`, startet sein Gateway neu und probiert den Schlüssel einmal aus.

   Die Anfrage wird wie üblich eingestuft und wartet auf Ihre Freigabe; Befehle und Audit-Log enthalten nur einen Verweis auf den Schlüssel. Laufende Unterhaltungen werden unterbrochen.
3. Danach teilt die Seite der App das Ergebnis mit (Host, Instanz, Lauschadresse und Port, nie den Schlüssel).

Die Container-Ausgabe von OpenClaw lässt sich genauso einschalten (`kind=openclaw`): Neben Gateway-Token und Lauschadresse wird dabei ihre OpenAI-kompatible Chat-API eingeschaltet. Nach dem Tokenwechsel müssen sich die Steueroberfläche und andere bereits verbundene Clients mit dem neuen Token neu anmelden; das neue Token liegt bei dieser App, Hostower zeigt es nie an. Die Kommandozeilen-Edition von OpenClaw geht ebenfalls: Der Befehl schreibt Lauschadresse, Port und Token des Gateways in `~/.openclaw/openclaw.json`, schaltet die Chat-API ein und startet das Gateway neu. Ist es nicht als Dienst installiert (`openclaw gateway install`), startet Hostower eines im Hintergrund, das nach einem Neustart des Hosts nicht von selbst wieder läuft; soll es dauerhaft laufen, zuerst als Dienst installieren.

Nur der Eigentümer kann diese Seite verwenden. Damit sie mit dem öffnenden Fenster Nachrichten austauschen kann, behält nur diese Seite `window.opener` (`Cross-Origin-Opener-Policy: unsafe-none`); alle anderen Seiten bleiben unverändert.

### Nach dem Verbinden einer anderen Anwendung mit Hermes Agent meldet die Weboberfläche ein falsches Passwort

Hat die Container-Ausgabe von Hermes Agent kein eigenes Passwort für die Weboberfläche, verwendet diese den API-Schlüssel. Beim Verbinden einer anderen Anwendung wird der API-Schlüssel ersetzt, das Anmeldepasswort ändert sich also mit, und Hostower zeigt den neuen Schlüssel nicht an.

Öffnen Sie unter **Apps → Installiert** bei dieser Instanz das Menü **Mehr** und klicken Sie auf **Einstellungen bearbeiten**. Wählen Sie bei **Passwort der Weboberfläche** ein App-Geheimnis oder klicken Sie auf **Neu**, um gleich eines zu erzeugen (vor dem Speichern notieren), lassen Sie **API-Schlüssel** auf **Unverändert lassen** und senden Sie ab. Nach der Genehmigung wird der Container einmal neu erstellt; melden Sie sich als `admin` mit dem neuen Passwort an. Bereits verbundene Anwendungen sind nicht betroffen, und ein späterer Wechsel des API-Schlüssels ändert das Anmeldepasswort nicht mehr.

### Das gewünschte Modell fehlt in der Liste, wenn ich ein KI-Werkzeug konfiguriere

Geben Sie den Modellnamen einfach in das Feld **Modell** ein, so wie er in der Dokumentation des Anbieters steht. Die Liste enthält nur Vorschläge und schränkt Ihre Eingabe nicht ein.

Die ersten Einträge sind eingebaute gängige Modelle (mit den Hostower-Versionen aktualisiert); die übrigen stammen aus dem öffentlichen Modellkatalog models.dev, die neuesten zuerst. Das Panel fragt diesen Katalog selbst ab; es braucht und verwendet Ihren API-Schlüssel dafür nicht, fragt nur beim Öffnen der Konfigurationsseite ab und speichert das Ergebnis einen halben Tag zwischen. Erreicht das Panel den Katalog nicht, stehen nur die eingebauten Einträge in der Liste. Für OpenRouter und eigene Endpunkte gibt es keine Vorschläge; tragen Sie den Namen selbst ein. <!-- hygiene:allow 公开的模型目录 -->

### Wie erfasse ich, wie viele Tokens die einzelnen KI-Tools verbrauchen?

Installieren Sie LiteLLM oder New API (im App-Katalog unter **KI-Tools**), lassen Sie die API-Adresse von Claude Code, Codex CLI und den anderen Tools darauf zeigen und stellen Sie für jedes Tool oder jede Person einen eigenen Schlüssel aus. Anzahl der Aufrufe, Token-Verbrauch und Kosten pro Schlüssel und pro Modell sehen Sie in der Verwaltungsoberfläche des Gateways selbst. Hostower selbst leitet Modellanfragen weder weiter noch zeichnet es sie auf.

### Wie verteile ich dieselbe Datei auf mehrere Hosts? Wie sammle ich Logs von mehreren Hosts ein?

Verwenden Sie **Dateisynchronisierung** in der linken Seitenleiste:

- **Auf Hosts verteilen**: Ziehen Sie die Dateien hinein (höchstens 20 auf einmal), geben Sie das Zielverzeichnis an und wählen Sie die Hosts aus. Aus jeder Datei wird eine Anfrage: Sie sehen zunächst, wohin auf jedem Host geschrieben wird und welche Risikostufe gilt; geschrieben wird erst nach der Genehmigung. Ein nicht vorhandenes Verzeichnis wird automatisch angelegt, eine gleichnamige Datei wird überschrieben. Für das Schreiben in Systemverzeichnisse muss das Anmeldekonto die nötigen Rechte haben; das Schreiben in sensible Pfade wie `/etc/ssh` wird als Hochrisiko eingestuft.
- **Von Hosts einsammeln**: Geben Sie das Verzeichnis und ein Dateinamensmuster an (etwa `*.log`; `*` steht für eine beliebige Zeichenfolge, `?` für ein einzelnes Zeichen), wählen Sie die Hosts und die Anzahl der Ebenen, die nach unten durchsucht werden, klicken Sie zuerst auf **Suchen**, um zu sehen, welche Dateien es gibt, und dann auf **Archiv herunterladen**. Im Archiv liegen die Dateien nach dem Schema „Hostname/Dateipfad“.

Grenzen beim Einsammeln: höchstens 200 Dateien pro Host, keine einzelne Datei größer als 100 MB und insgesamt nicht mehr als 1 GB pro Download; Dateien, die sich nicht lesen lassen (private Schlüssel, Dateien mit Zugangsdaten oder Dateien, für die dem Anmeldekonto die Rechte fehlen), und solche über den Grenzen werden im Archiv in „_跳过的文件.txt“ (übersprungene Dateien) vermerkt. Die Suche ist eine reine Leseabfrage; jede heruntergeladene Datei wird im Audit festgehalten.

### Wie werden Images mit festen Versions-Tags (etwa `v3.9.0`) aktualisiert?

Die Seite **Container** liest die Tag-Liste aus der Registry:

- Gibt es innerhalb derselben Hauptversion eine neuere Version, wird **Neue Version vX** angezeigt; beim Aktualisieren wird auf den neuen Tag gewechselt und der Container mit denselben Einstellungen neu erstellt.
- Eine neuere Hauptversion wird nur erwähnt, nie automatisch übernommen: Upgrades auf eine neue Hauptversion können inkompatible Änderungen enthalten, lesen Sie daher zuerst die Versionshinweise.
- Container-Apps aus dem Katalog funktionieren genauso: Wenn der Katalog eine feste Version vorgibt und Upstream in derselben Hauptversion eine neuere veröffentlicht, zeigt **Installiert** **Aktualisierbar auf vX**, und beim Aktualisieren wird auf den neuen Tag gewechselt (bei der Freigabe ist die neue Compose-Datei zu sehen). Sind automatische Update-Anfragen eingeschaltet, wird auch diese Anfrage für Sie gestellt; aktualisieren Sie die Instanz selbst, bevor Sie sie freigeben, wird die automatische Anfrage nach Abschluss Ihres Updates zurückgezogen, und es bleibt nichts freizugeben. Der gewechselte Tag wird für die Instanz gespeichert, sodass Einstellungsänderungen und Migrationen ihn beibehalten; sobald der Katalog dieselbe oder eine neuere Version enthält, folgt das nächste Update wieder dem Katalog.

**Welche App-Updates können automatisch laufen?**

Aktivieren Sie unter **Apps → Installiert** die Option „Updates automatisch anfragen“. Nach einer Identitätsprüfung kann der Eigentümer „App-Updates automatisch ausführen“ aktivieren. Vom System angeforderte L1-Updates starten dann sofort. Beim Aktivieren dieses globalen Schalters zieht Hostower ausstehende automatische Update-Anfragen zurück und reicht sie mit den neuen Einstellungen erneut ein.

**L2 ist standardmäßig deaktiviert.** Suchen Sie unter **Automatische L2-Updates → Instanzen verwalten** die App-Instanz auf dem gewünschten Host, aktivieren Sie den Schalter und bestätigen Sie Ihre Identität. Das gilt nur für neue Anfragen. Wird dieselbe App unter demselben Instanznamen erneut installiert, bleibt die Freigabe bestehen. Widerrufen Sie sie vor einem Wechsel des Einsatzzwecks. Für manuelle Installationen, Updates und Deinstallationen gilt das übliche Genehmigungsverfahren.

**Anfragen warten schon auf Genehmigung?** Auf derselben Seite kann der Eigentümer **Gemeinsam prüfen** öffnen, bis zu 50 automatische Update-Anfragen auswählen, prüfen und gemeinsam genehmigen. Enthält die Auswahl L2, geben Sie bei einem Host dessen Namen oder bei mehreren die Anzahl unterschiedlicher Hosts ein und bestätigen einmal Ihre Identität. L3-Anfragen werden weiterhin einzeln genehmigt.

Im Update-Dialog lässt sich „Altes Image nach erfolgreichem Update löschen“ ankreuzen: Das alte Image wird erst gelöscht, nachdem der neue Container läuft; verwendet es noch ein anderer Container, lehnt Docker das Löschen ab, ohne das Update zu beeinträchtigen. Dieser Browser merkt sich die Wahl. Für ein Zurücksetzen nach dem Löschen muss die alte Version erneut gezogen werden.

Container-Apps aus dem App-Store funktionieren genauso: Beim Aktualisieren auf der Apps- oder der Container-Seite gibt es in der Rückfrage dasselbe Kästchen „Altes Image nach erfolgreichem Update löschen“. Vor dem Absenden liest das Panel die Images, die jeder Container der Instanz gerade verwendet: Bei geändertem Tag wird der alte Tag gelöscht, bei erneut gezogenem gleichem Tag das alte Image über seine ID. Die zu löschenden Images stehen am Ende des Update-Befehls und sind bei der Freigabe sichtbar. Automatisch gestartete Updates behalten das alte Image standardmäßig: Aktivieren Sie unter Apps → Installiert bei „Updates automatisch anfragen“ die Option „Alte Images nach automatischen Updates löschen“, dann wird nach jedem erfolgreichen Update das ersetzte Image gelöscht.

### Alte Image-Versionen sammeln sich an. Wie räume ich auf?

In der Liste „Images“ auf der Containerseite ist jedes Image als „In Verwendung“ (gefolgt von den Containern, die es nutzen, laufend oder gestoppt) oder „Unbenutzt“ markiert. Auf „Alle unbenutzten auswählen“ klicken oder nach „Unbenutzt“ filtern und einzeln ankreuzen, dann „Löschen“: Die gewählten Images werden zu einem einzigen `docker rmi`-Befehl, als eine Anfrage eingereicht und erst nach Freigabe ausgeführt. Verwendete Images lassen sich nicht ankreuzen, ihr Löschknopf ist deaktiviert; zuerst die Container löschen, die sie nutzen. Selbst bei einer Fehleinschätzung lehnt Docker das Löschen eines noch referenzierten Images selbst ab.

### Kann ich Volumes löschen? Welche sind ungenutzt?

„Volumes“ unten auf der Seite „Container“ zeigt jedes Volume des Hosts: Größe, welche Container es benutzen und wann es angelegt wurde. Bei Volumes von Apps aus dem App-Katalog steht die App dabei.
Volumes, die kein Container benutzt, lassen sich löschen, auch mehrere auf einmal. Die Daten darin sind endgültig weg, daher ist es eine L2-Anfrage mit Eingabe des Hostnamens.

- Laufende und gestoppte Container zählen beide als Verwendung: Ein gestoppter Container gibt sein Volume nicht frei.
- Volumes noch installierter Apps lassen sich hier nicht löschen; wählen Sie dafür „Deinstallieren und Daten löschen“ auf der Seite „Apps“. „Übrig von der deinstallierten App …“ sind bei der Deinstallation behaltene Daten; eine unter gleichem Namen neu installierte App nutzt sie weiter.
- „Anonyme Volumes“ mit einem langen Namen aus Buchstaben und Ziffern entstehen, wenn ein Container keinen Namen angibt, und bleiben nach dessen Löschung oft zurück. Prüfen Sie, dass nichts Wichtiges darin liegt.
- Docker misst die Größen bei Bedarf. Bei vielen oder sehr großen Volumes wird es eventuell nicht fertig, dann steht dort „—“; auch die Größe von Netzwerk-Volumes ist unbekannt.

### Wie sichere ich die Daten einer App, und wie stelle ich sie wieder her?

Unter „Apps → Installiert“ gibt es im Mehr-Menü einer Container-App „Sichern und wiederherstellen“.

- **Sicherung**: packt die gewählten Volumes und die Dateien im App-Ordner in ein Archiv, das auf dem Host der App unter `~/.hostower/app-backups/<Instanz>/` bleibt. Standardmäßig wird die App dabei angehalten, damit Datenbankdateien stimmig bleiben, und läuft danach von selbst weiter. Sofort sichern oder täglich, wöchentlich oder monatlich, wobei nur die letzten Sicherungen bleiben (wie viele, legen Sie selbst fest: 1 bis 60). Haben sich viele angesammelt, löscht „Alte aufräumen“ auf einmal alle bis auf die letzten; auch einzelne Sicherungen lassen sich löschen.
- **Eine geplante Sicherung** ist eine gewöhnliche geplante Aufgabe: Beim Speichern bestätigen Sie einmal Ihre Identität, danach läuft sie pünktlich; sie steht auch auf der Seite „Zeitpläne“. Kommen durch ein App-Update Volumes hinzu oder fallen weg, schlägt die Sicherung fehl und bittet um erneutes Speichern, statt stillschweigend etwas auszulassen.
- **Wiederherstellung**: hält die App an, sichert die jetzigen Daten, setzt die Daten der Sicherung ein und startet die App. Schlägt ein Schritt fehl, wird der vorherige Zustand wiederhergestellt. Nach einem misslungenen Update lässt sich auch „Auch die damalige Version und ihre Einstellungen zurückholen“ ankreuzen.

Nicht enthalten: die Geheimnisse der App (`.env`), in den Container eingehängte Host-Ordner und anonyme Volumes. Beim Deinstallieren einer App bleiben ihre Sicherungen standardmäßig erhalten und lassen sich nach einer Neuinstallation mit demselben Instanznamen wiederherstellen. Brauchen Sie sie nicht mehr, setzen Sie im Deinstallationsdialog den Haken bei „Auch die Sicherungen löschen“. Eine geplante Sicherung wird durch das Deinstallieren nicht gestoppt; stoppen Sie sie auf der Seite „Zeitpläne“.

Die Sicherungen liegen auf demselben Host wie die App und schützen vor versehentlichem Löschen und misslungenen Upgrades. Gegen den Ausfall des Hosts hilft nur, sie auf einen anderen Host zu kopieren (siehe nächste Frage) oder herunterzuladen (über 100 MB geht das nicht über die Seite; nehmen Sie `scp`).

### Wie lege ich eine App-Sicherung zusätzlich auf einem anderen Host ab, und wie stelle ich sie wieder her, wenn der Host ausfällt?

Klicken Sie in der Liste unter „Sichern und wiederherstellen“ auf „Auf einen anderen Host kopieren“, wählen Sie den Zielhost und nach bestandener Prüfung „Kopieren“; genehmigen Sie das einmal auf der Webseite. Der Zielhost holt die Sicherung mit einem Einmalschlüssel direkt vom Quellhost, nicht über das Panel. Danach prüft er Größe und SHA-256 und löscht die Kopie bei Abweichung, es bleibt also nie eine halbe Kopie liegen.

Kopierte Sicherungen stehen unter der Tabelle in „Apps → Installiert“, mit Herkunftshost und dem Host, auf dem sie liegen; dort lassen sie sich auch löschen. Die Dateien liegen auf dem Zielhost in `~/.hostower/app-backups-from/<Quellhost>/<Instanz>/`. Geplante Sicherungen räumen sie nicht auf; löschen Sie sie selbst, wenn Sie sie nicht mehr brauchen.

So stellen Sie aus einer Kopie wieder her:

1. Gibt es den ursprünglichen Host noch, klicken Sie auf „Zurückholen“ und wählen ihn. Ist er ausgefallen, installieren Sie zuerst dieselbe App mit demselben Instanznamen auf einem neuen Host.
2. Klicken Sie auf „Zurückholen“ und wählen Sie den Host, auf dem die App installiert ist. Die Sicherung liegt dann wieder bei den eigenen Sicherungen der App.
3. Öffnen Sie bei dieser App „Sichern und wiederherstellen“ und stellen Sie diese Sicherung wieder her.

Sicherungen enthalten die Geheimnisse der App (`.env`) nicht. Auf einem neuen Host müssen Sie bei der Installation dieselben Geheimnisse wie vorher angeben, sonst kann die App ihre eigenen Daten möglicherweise nicht öffnen. Bewahren Sie sie getrennt auf oder verwenden Sie die unter „Zugangsdaten“ gespeicherten.

Der Zielhost muss den Quellhost per SSH erreichen. Sind beide im selben privaten Netz oder Tunnel, tragen Sie bei der Prüfung die dortige Adresse ein. Kopiert wird nur von Hand; planen lässt es sich nicht.

### Kann ich die Daten einer App vor dem Aktualisieren sichern?

Ja. Beim Aktualisieren auf der Apps- oder der Container-Seite ist in der Rückfrage „Zuerst die Daten sichern“ angekreuzt (die letzte Wahl wird gemerkt): Die Daten der App werden zuerst auf ihrem Host gepackt, und nur wenn das gelingt, wird aktualisiert. Während des Packens hält die App kurz an.

Geht beim Update etwas schief: Unter „Sichern und wiederherstellen“ die Sicherung von vor dem Update wählen und ankreuzen, dass auch die damalige Version samt Einstellungen zurückkommt. Version und Daten sind dann zusammen wieder auf dem Stand von vorher.

- Diese Sicherung kommt standardmäßig nur hinzu, ältere werden nicht gelöscht. Um die Anzahl zu begrenzen, setzen Sie im selben Dialog den Haken bei „Sicherungen je App begrenzen“ und legen die Anzahl fest (sie wird gemerkt): Nach einem erfolgreichen Update werden ältere gelöscht. Gibt es welche zu löschen, wird das Update als riskante Aktion (L2) genehmigt.
- Für Apps mit geplanter Sicherung gilt diese Anzahl nicht: Der nächste geplante Lauf räumt nach seiner eigenen Anzahl auf, und es gilt dieselbe Auswahl der Daten.
- Apps ohne Daten (etwa der SOCKS5-Proxy) und Kommandozeilenwerkzeuge haben keinen Sicherungsschritt.
- Automatisch gestartete Updates sichern die Daten standardmäßig nicht vorher. Aktivieren Sie unter Apps → Installiert bei „Updates automatisch anfragen“ die Option „Vor automatischen Updates Daten sichern“, dann laufen auch sie erst nach einer erfolgreichen Sicherung. Diese Sicherungen bleiben erhalten; bei Apps mit geplanter Sicherung räumt diese sie nach ihrer eigenen Anzahl mit auf.

### Woran sehe ich, welche Apps keine Sicherung haben? Werde ich benachrichtigt, wenn eine geplante Sicherung fehlschlägt?

Unter „Apps → Installiert“ steht bei jeder App mit Daten eine kleine Zeile unter dem Namen: wie lange die letzte Sicherung her ist, ob Sicherungen geplant sind, oder „Keine Sicherung“. Ein Klick öffnet „Sichern und wiederherstellen“. Apps ohne Daten (etwa der SOCKS5-Proxy) haben diese Zeile nicht.

Ist eine geplante Sicherung fehlgeschlagen, übersprungen worden oder gibt es seit mehr als zwei Zyklen nichts Neues, wird die Zeile zur Warnung und es kommt die Meldung „App-Sicherung überfällig“. Das Panel prüft stündlich, welche Sicherungen auf dem Host wirklich vorhanden sind. Erinnert wird je App nur einmal; sobald es eine neue Sicherung gibt (auch eine manuelle), ist alles wieder in Ordnung, ohne weitere Meldung. Hosts, die offline sind, werden übersprungen; dafür gibt es eine eigene Meldung.

Beim Aktualisieren werden vorhandene Benachrichtigungskanäle automatisch dafür angemeldet. Ist kein Kanal angemeldet, läuft die Prüfung nicht, die Liste zeigt den Stand trotzdem.

### Wie verschiebe ich eine App samt Daten auf einen anderen Host?

Unter „Apps → Installiert“ hat jede Container-App die Schaltfläche „Auf einen anderen Host migrieren“. Wählen Sie den neuen Host; Hostower prüft zuerst beide Hosts nur lesend und zeigt dann ein Bestätigungsblatt:

- **Version**: Der neue Host holt das Image über seinen Digest, und nach dem Start wird die Image-ID noch einmal verglichen – es ist genau das Image, das auf dem alten Host läuft, ohne nebenbei ein Upgrade. Beide Hosts müssen dieselbe CPU-Architektur haben; ein auf dem Host selbst gebautes Image hat keinen Digest und kann nicht umgezogen werden.
- **Umzuziehende Daten**: die Volumes der App und die Dateien in ihrem App-Verzeichnis, einzeln mit Größe aufgeführt. Sie können auch nur einen Teil ankreuzen.
- **Alles, was die Container tatsächlich einhängen**: von den laufenden Containern gelesen (`docker inspect`), mit dem Verbleib jedes Eintrags – nichts wird stillschweigend ausgelassen.
- **Wird nicht umgezogen, und Sie müssen bestätigen, es gesehen zu haben**: in die Container eingehängte Host-Verzeichnisse (etwa `/srv/media` als Speicher – es wird nicht vom App-Katalog verwaltet und kann groß sein; das Blatt zeigt, ob derselbe Pfad auf dem neuen Host existiert, vorbereiten müssen Sie ihn selbst), anonyme Volumes und Dateien, die im Container außerhalb jedes Mounts geschrieben wurden (sie gehen beim Neuerstellen des Containers ohnehin verloren).
- **App-Secrets**: werden nie vom alten Host kopiert. Hostower schreibt die Umgebungsdatei auf dem neuen Host aus dem Anmeldedaten-Speicher; deshalb wählen Sie die Secrets, die die App jetzt verwendet, noch einmal aus.

Die Daten gehen **direkt** vom alten zum neuen Host, nicht über den Host, auf dem Hostower läuft: Der neue Host erzeugt einen einmaligen SSH-Schlüssel, und der alte Host erlaubt diesem Schlüssel nur, ein festes, nur lesendes Skript auszuführen (es kann nur die ausgewählten Daten lesen), nur von der Adresse des neuen Hosts aus und nur für einige Stunden; nach der Übertragung wird er sofort entfernt. Der neue Host muss also den SSH-Port des alten erreichen können; liegen beide im selben privaten Netz, können Sie im Blatt die private Adresse eintragen. Bevor irgendetwas verändert wird, gibt es eine Testverbindung, und nach der Übertragung wird jede Datei per SHA-256 verglichen.

Der gesamte Umzug ist eine einzige Anfrage (hohes Risiko, L2), einmal genehmigt und der Reihe nach ausgeführt; die Anfrageseite zeigt für jeden Schritt den Befehl, den Rollback-Befehl und die Ausgabe. Schlägt ein Schritt fehl, werden die bereits erledigten Schritte in umgekehrter Reihenfolge zurückgerollt: Der neue Host wird aufgeräumt, und die App auf dem alten Host wird wieder gestartet.

Nach einem erfolgreichen Umzug bleibt die App auf dem alten Host gestoppt und ist als „Nach … migriert“ markiert; sie lässt sich nicht mehr starten oder aktualisieren, ihre Daten bleiben unverändert. Wenn auf dem neuen Host alles passt, klicken Sie in der Zeile des alten Hosts auf „Deinstallieren“ und haken das Löschen der Daten an. Panel-Adresse, Reverse-Proxy-Sites und DNS ziehen nicht mit um – stellen Sie sie selbst auf den neuen Host um.

---

## Sites, Zertifikate und Fail2ban

### Caddy oder Nginx?

Auf der Seite „Netzwerk“ des Hosts lassen sich beide mit einem Klick installieren (aus den Systempaketquellen), und beide bieten die drei Site-Typen Reverse-Proxy, statisches Verzeichnis und Weiterleitung.

- **Caddy** holt und erneuert HTTPS-Zertifikate automatisch und macht am wenigsten Arbeit. Nehmen Sie es, wenn nichts dagegen spricht.
- **Nginx** passt, wenn Sie Nginx kennen oder auf dem Host schon Nginx-Konfiguration liegt. Zertifikate kommen automatisch von Let's Encrypt (Hostower installiert certbot mit, certbot erneuert nach eigenem Zeitplan) oder aus vorhandenen Zertifikaten auf dem Host.

Beide brauchen die Ports 80 und 443, daher installiert Hostower pro Host nur einen. Es verwaltet nur die Dateien, die es selbst schreibt (`/etc/caddy/sites.d/`, `/etc/nginx/conf.d/hostower-*.conf`); vorhandene Konfiguration auf dem Host bleibt unberührt. Die Sites-Karte hat eine **Anleitung**, die vom DNS-Eintrag bis zum Öffnen der Site Schritt für Schritt hindurchführt.

### Wie deinstalliere ich Caddy oder Nginx?

Auf der Sites-Karte auf **Caddy deinstallieren** (oder **Nginx deinstallieren**) klicken: Der Dienst stoppt, das Paket wird deinstalliert, und die Sites auf diesem Host stoppen mit. Standardmäßig bleibt die Konfiguration auf dem Host, sodass eine Neuinstallation sie wieder aufgreift. Mit **Auch die Konfiguration löschen** löscht Caddy `/etc/caddy` und die bezogenen Zertifikate, Nginx löscht `/etc/nginx` (von certbot bezogene Zertifikate bleiben erhalten).

Öffnen Sie das Panel über eine Site auf diesem Host (etwa weil das Panel selbst darüber per Reverse-Proxy veröffentlicht ist), lässt die Seite das Deinstallieren nicht zu, damit sich das Panel danach noch öffnen lässt. Öffnen Sie das Panel zuerst über eine andere Adresse und versuchen Sie es dann erneut.

### Das Let's-Encrypt-Zertifikat ließ sich nicht beziehen

Schlägt es fehl, wird die Site vorerst per HTTP ausgeliefert, andere Sites bleiben unberührt. Häufige Ursachen:

- Die Domain zeigt noch nicht auf diesen Host (oder die DNS-Änderung ist noch nicht verteilt).
- Port 80 ist von außen nicht erreichbar: Host-Firewall und Sicherheitsgruppe des Cloud-Anbieters müssen beide 80 und 443 erlauben.
- Ein anderes Programm belegt Port 80.
- Zu viele Anfragen für dieselbe Domain in kurzer Zeit haben die Limits von Let's Encrypt erreicht (höchstens 5 Zertifikate pro Woche für dieselben Domains).

Danach die Site entfernen und neu anlegen.

Beim Hinzufügen einer Site prüft das Panel zuerst von seiner Seite aus, wohin die Domain aufgelöst wird, und warnt, wenn es nicht die Adresse dieses Hosts ist (hinter NAT oder einem CDN kann das ein Fehlalarm sein). Lässt die Firewall (ufw oder firewalld) die Ports, die die Site braucht, noch nicht zu (80 und 443 bei einer HTTPS-Site mit Zertifikat), bietet der Dialog „Auch freigeben“ an, zusammengefasst in derselben Anfrage wie das Hinzufügen der Site (Firewall-Änderungen sind hohes Risiko, beim Freigeben wird die Identität erneut bestätigt). Sicherheitsgruppen des Cloud-Anbieters erreicht das Panel nicht; öffne sie selbst.

### Die Karte „Sites“ zeigt „Caddy · Läuft nicht“

Ist er installiert, aber der Dienst läuft nicht, ist keine Site auf diesem Host erreichbar und es wird kein Zertifikat angefordert. Klicken Sie daneben auf „Caddy starten“ (für Nginx gilt dasselbe); nach der Genehmigung wird es ausgeführt. Auch beim Hinzufügen oder Entfernen einer Site wird der Dienst gestartet, falls er nicht läuft.

Schlägt der Start fehl, enthält die Ausgabe der Anfrage das aktuelle Log des Dienstes. Häufigste Ursache ist ein anderes Programm, das Port 80 oder 443 belegt, etwa ein selbst eingerichteter Caddy, Nginx oder Container auf dem Host. Beenden Sie, was den Port belegt, und starten Sie erneut.

### Eine Site zeigt 502 und die Liste sagt „Niemand lauscht“

Leitet eine Reverse-Proxy-Site an eine Adresse und einen Port auf diesem Host weiter und lauschte dort bei der Erkennung kein Programm, markiert die Site-Liste auf der Netzwerkseite das neben dem Ziel. Meist ist die App gestoppt oder ihre Listen-Adresse bzw. ihr Port hat sich geändert: Wechselt die Listen-Adresse zum Beispiel von `127.0.0.1` auf eine Tunneladresse, kann eine Site, die an `127.0.0.1` weiterleitet, keine Verbindung mehr aufbauen. Klicke auf „Site bearbeiten“ und stelle „Weiterleiten an“ auf die Adresse, auf der die App jetzt lauscht (für eine Tunneladresse „Andere Adresse…“ wählen und eintragen). Laufen Container mit abgeschaltetem userland-proxy von Docker, kann diese Markierung ein Fehlalarm sein.

Änderst du Listen-Adresse oder Port unter „Einstellungen ändern“, listet die Vorschau zuerst die Sites, die danach nicht mehr funktionieren. Mit „Über die Domain eines anderen Hosts veröffentlichen“ werden diese Sites in derselben Anfrage auf die Tunneladresse umgestellt (und beim Zurückrollen zurückgestellt); Sites mit einem vorhandenen Zertifikat lassen sich nicht automatisch ändern, du wirst gebeten, sie selbst anzupassen.

### Port 443 wird schon von 3x-ui (Xray) belegt

Zwei Programme können nicht auf demselben Port lauschen. Verlegen Sie den Xray-Inbound auf einen anderen Port, oder geben Sie der Site eine Adresse mit Port (z. B. `app.example.com:8443`); dann kann Nginx nur ein vorhandenes Zertifikat nutzen, Caddy holt weiterhin automatisch eines.

Beide können sich 443 auch teilen: Xray belegt 443, verteilt nach dem Domainnamen im TLS-Handshake (SNI) und reicht Verbindungen, die nicht für Xray bestimmt sind, an Caddy weiter. Üblich ist, `dest` oder den Fallback von VLESS + Reality auf `127.0.0.1:8443` zeigen zu lassen und der Site die Adresse `app.example.com:8443` zu geben. Die Verteilung sieht nur den Namen im Handshake und entschlüsselt nichts, daher stören sich beide nicht. Fällt Xray aus, ist aber auch die Website nicht erreichbar, und Caddy kann 443 nicht zum Beziehen von Zertifikaten nutzen (eine Adresse mit Port kann weiterhin über Port 80 eines beziehen). All das wird in der Konfiguration von Xray eingestellt; Hostower ändert sie nicht für Sie.

Wenn Port 443 von Nginx nach Domain verteilt wird (`stream` mit `ssl_preread`, in der Konfiguration steht ein `map $ssl_preread_server_name …`) und die Tabelle bereits Domains an den Port des lokalen Caddy schickt (zum Beispiel `127.0.0.1:8443`), erkennt Hostower das beim Hinzufügen einer Site: Die Domain-Site kommt automatisch auf diesen Caddy-Port, und dieselbe Anfrage ergänzt eine Zeile für die Domain in der Tabelle (mit der Markierung `# hostower` am Zeilenende). Vorher wird gesichert; schlägt `nginx -t` oder das Neuladen fehl, wird die alte Datei zurückgespielt. Beim Entfernen der Site wird nur diese Zeile gelöscht. Eigene Zeilen und die übrige Konfiguration bleiben unberührt; steht die Domain schon mit einem anderen Ziel in der Tabelle, wird nichts geändert und Sie werden gebeten, das zuerst selbst anzupassen.

### Ein Host mit guter Anbindung soll als Eingang für einen Dienst auf einem anderen Host dienen

Angenommen, Host A hat die bessere Route und Host B den Speicherplatz: Browser sollen sich mit A verbinden, und A leitet an eine App auf B weiter.

1. Zuerst die beiden Hosts über einen verschlüsselten Tunnel verbinden, auf eine von zwei Arten: Im Reiter **Netzwerk** beider Hosts **Tailscale** installieren und **Netz beitreten** (dasselbe Tailscale-Konto; die Anmeldung geht im Browser, oder Sie speichern zuerst einen Auth-Schlüssel als App-Secret und wählen ihn aus – der Schlüssel erscheint weder in Befehlen noch im Audit-Protokoll), danach hat jeder Host eine interne `100.x`-Adresse; oder die beiden per **WireGuard** verbinden (siehe „Wie verbinde ich zwei Hosts mit WireGuard?“ weiter unten), danach hat jeder Host eine Tunneladresse.
2. Im Reiter **Netzwerk** von A eine Site vom Typ Reverse-Proxy hinzufügen, unter **Weiterleiten an** die Tailscale-Adresse oder WireGuard-Tunneladresse von B wählen (sie wird angeboten, sobald Sie den Netzwerk-Reiter von B einmal geöffnet haben; sonst **Andere Adresse** wählen und eintragen) und den Port der App auf B angeben.

Die Strecke von A nach B läuft dann durch einen verschlüsselten Tunnel, und der Port von B muss nicht ins Internet geöffnet werden. Drei Punkte sind zu beachten: Die App auf B darf nicht nur auf `127.0.0.1` lauschen; Uploads und Downloads zählen beide zum Traffic von A; Installation eines Tunnels, Beitritt, Änderungen der Einstellungen und Trennen sind Vorgänge mit hohem Risiko, die bei der Genehmigung eine erneute Verifizierung erfordern.

Für eine Container-App aus dem App-Katalog auf B ist die beste Listen-Adresse die Tunneladresse von B (bei der Installation oder unter **Einstellungen ändern** listet die Auswahl die Tailscale- und WireGuard-Adressen von B auf): Der Port ist dann nur durch den Tunnel erreichbar, nicht aus dem Internet, ohne zusätzliche Firewall-Regeln. Wählen Sie eine Tunneladresse, schaltet Hostower auf B zusätzlich `net.ipv4.ip_nonlocal_bind` ein (in `/etc/sysctl.d` geschrieben), denn beim Booten kommt die Tunnelschnittstelle oft erst nach Docker hoch, und ohne diese Einstellung startet der Container nicht, weil er sich nicht an die Adresse binden kann; dafür muss das Anmeldekonto root sein oder sudo ohne Passwort haben. Wählen Sie stattdessen `0.0.0.0`, umgehen von Docker veröffentlichte Ports Host-Firewalls wie ufw – sperren Sie sie dann in der Sicherheitsgruppe Ihres Cloud-Anbieters.

Ohne Tunnel können Sie direkt die öffentliche Adresse von B eintragen, aber diese Strecke ist unverschlüsseltes HTTP, und der Port von B sollte nur für die IP von A freigegeben sein.

Für Container-Apps aus dem App-Markt geht das in einem Schritt: Unter Installiert im Menü „Mehr“ der App „Über die Domain eines anderen Hosts veröffentlichen“ wählen, Eingangshost auswählen und Domain eintragen. Das Panel prüft zuerst, ob die beiden Hosts per Tunnel verbunden sind und der Eingangshost Caddy hat, und erstellt dann eine mehrstufige Anfrage, die einmal genehmigt wird: Die Lauschadresse der App wird auf ihre Tunneladresse gesetzt (entfällt, wenn sie es schon ist), und auf dem Eingangshost wird eine Reverse-Proxy-Site angelegt (verteilt Nginx Port 443 nach Domain, wird die Domain auch in dessen Tabelle eingetragen; siehe vorigen Eintrag). Schlägt der Site-Schritt fehl, wird die Lauschadresse zurückgesetzt. Danach verwendet „Panel öffnen“ automatisch diese Domain. Sites auf dem Host der App, die an diese App weiterleiteten (zum Beispiel an `127.0.0.1`), werden in derselben Anfrage auf die Tunneladresse umgestellt und funktionieren daher weiter, wenn sich die Listen-Adresse ändert. Hat die App eine Einstellung „Öffentliche URL“ (etwa Lumibox), kannst du ankreuzen, sie ebenfalls auf die neue Domain zu ändern: Solche Apps akzeptieren nur eine öffentliche URL, und Passkeys, Login-Cookies und Freigabelinks basieren darauf, funktionieren also von keiner anderen Adresse aus.

### Kann ich das Hostower-Panel unter mehreren Adressen öffnen?

Ja. Zum Beispiel führt `https://panel.example.com` direkt zum Host mit dem Panel, und `https://cn.panel.example.com` läuft über einen anderen Host mit besserer Anbindung (siehe die vorige Frage). Tragen Sie sie unter „Einstellungen → Panel → Alternativadressen“ ein, eine pro Zeile, höchstens 10. Das Speichern erfordert eine Verifizierung, die Änderung wirkt nach einem Neustart. Alternativ geht die Umgebungsvariable `HOSTOWER_ALT_URLS` (durch Leerzeichen oder Kommas getrennt).

- Alternativadressen müssen `https://` sein und die Domain der öffentlichen URL selbst oder eine ihrer Subdomains. So funktioniert Passkey auf jeder Adresse, und keine fremde Website wird als das Panel selbst behandelt. Solange die öffentliche URL eine IP ist, lassen sich keine Alternativadressen setzen.
- Der weiterleitende Host muss den ursprünglichen `Host`-Header durchreichen (Caddy tut das standardmäßig), sonst können Live-Seiten keine Verbindung aufbauen.
- Links, Benachrichtigungen, Single-Sign-on-Callbacks und die MCP-Adresse des Panels verwenden weiterhin die öffentliche URL.

### Ich möchte mich mit einem Konto am Panel, an 3x-ui, OpenList und anderen Apps anmelden

Installieren Sie **Authelia** (einheitliche Anmeldung) aus dem App-Katalog, dann:

1. Geben Sie bei der Installation die Domain der Anmeldeseite (zum Beispiel `auth.example.com`), einen Benutzernamen und eine E-Mail an und wählen Sie ein App-Secret als Passwort. Seiten, die es nutzen, müssen unter der übergeordneten Domain (`example.com`) liegen, damit der Anmeldestatus gilt.
2. Legen Sie im Tab Netzwerk eine Reverse-Proxy-Seite (HTTPS) für die Anmeldedomain an, die auf den Port von Authelia weiterleitet. Liegen Einstieg und Authelia auf verschiedenen Hosts, leiten Sie auf die Tailscale-Adresse dieses Hosts weiter und setzen die Listen-Adresse von Authelia auf die Tailscale-Adresse dieses Hosts (in der Auswahl wählbar; der Port ist dann nur durch den Tunnel erreichbar).
3. Öffnen Sie die Anmeldeseite, melden Sie sich mit Benutzername und Passwort an und richten Sie unter deren „Einstellungen“ Einmalcodes und eine Passkey ein. Der dabei verlangte Bestätigungscode kommt nicht per Mail, sondern wird in eine Datei geschrieben; wie Sie ihn lesen, steht in der nächsten Frage.
4. Klicken Sie unter „Installiert“ in der Zeile von Authelia auf „Einheitliche Anmeldung“: Wählen Sie die Anmeldeanforderung (standardmäßig zwei Schritte: Passwort plus Einmalcode oder Passwort plus Passkey; ein Schritt ist auch möglich), ob eine Passkey allein genügt, und tragen Sie die angebundenen Apps ein.

Es gibt zwei Wege, eine App anzubinden:

- **Die App unterstützt OIDC** (OpenList, Open WebUI, Portainer, New API u. a.): Fügen Sie sie unter „Einheitliche Anmeldung“ mit ihrer Callback-Adresse und einem App-Secret als Client-Secret hinzu und tragen Sie dann in den Einstellungen der App den Aussteller (die Adresse der Anmeldeseite), die Client-ID und dasselbe Secret ein. Auch das Panel selbst lässt sich anbinden: Klicken Sie auf „Dieses Panel anbinden“ und, sobald das gilt, auf „Single Sign-on des Panels darauf richten“.
- **Die App unterstützt kein OIDC** (etwa 3x-ui): Schalten Sie im Tab Netzwerk an ihrer Seite „Anmeldung erforderlich“ ein und tragen Sie Adresse und Port von Authelia ein. Nicht angemeldete Besucher landen auf der Anmeldeseite; Pfade, die Clients nutzen, etwa Abo-Links, WebDAV und Freigabelinks, tragen Sie unter „Pfade ohne Anmeldung“ ein. Das eigene Passwort der App bleibt bestehen, Sie melden sich also zweimal an, aber Fremde sehen nicht einmal die Anmeldeseite der App.

Änderungen an der einheitlichen Anmeldung werden wie Hochrisiko-Operationen freigegeben (Sie bestätigen sich bei der Freigabe erneut), denn sie legen fest, wer sich bei welchen Seiten und Apps anmelden kann. Neue Einstellungen werden zuerst im Container geprüft und gelten nur, wenn sie bestehen; sonst bleibt alles, wie es ist. Fällt Authelia aus oder hat Probleme, öffnen sich Seiten mit Anmeldepflicht nicht mehr (es wird nichts durchgelassen), während die eigenen Anmeldewege des Panels weiter funktionieren – lassen Sie Single Sign-on deshalb nicht als einzigen Anmeldeweg des Panels übrig.

### Authelia verlangt beim Einrichten von Einmalcodes oder Passkeys einen Bestätigungscode, aber es kommt keine Mail

Das Authelia aus dem App-Katalog verschickt keine Mails: Benachrichtigungen, die sonst per Mail kämen, auch dieser Code, werden in `/config/notification.txt` im Container geschrieben.

1. Klicken Sie in den „Einstellungen“ von Authelia auf „Hinzufügen“ und warten Sie, bis die Seite meldet, dass ein Code gesendet wurde. Erst dann wird er geschrieben; vorher ist die Datei leer.
2. Führen Sie in einem Terminal auf dem Host aus (der Container heißt „<Instanz>-authelia“; heißt Ihre Instanz nicht `authelia`, setzen Sie deren Namen ein):

   ```bash
   sudo docker exec authelia-authelia cat /config/notification.txt
   ```

3. Die Zeichenfolge zwischen den beiden gestrichelten Linien ist der Code; geben Sie ihn auf der Seite ein. Er gilt einmal und läuft nach wenigen Minuten ab; wenn Sie einen neuen anfordern, lesen Sie den neuesten Block am Ende der Datei.

Der Container schreibt die Datei als root, und nur root kann sie lesen; im Tab Dateien des Hosts lässt sie sich daher nicht öffnen, nutzen Sie den Befehl oben. Wenn Sie unsicher sind, macht der Widerrufslink in der Benachrichtigung den Code ungültig, und Sie können einen neuen anfordern.

### Was prüft der Sicherheitscheck, und was tun bei „Dringend“?

Es ist der Tab „Sicherheit“ eines Hosts. Er fasst vorhandene, rein lesende Prüfungen zusammen und bewertet jeden Punkt: ob SSH Passwörter akzeptiert, ob root sich so anmelden kann, Konten ohne Passwort, ob Firewall und Fail2ban laufen, welche Ports nach außen offen sind, ob Docker Ports an der Firewall vorbei öffnet, ausstehende Sicherheitsupdates und ob ein Neustart nötig ist.

- **Dringend**: geht unbehandelt leicht schief, etwa öffentliches SSH mit Passwörtern ohne Fail2ban oder ein Datenbankport im öffentlichen Netz. Nur diese Punkte erscheinen in der Übersicht unter „Handlungsbedarf“.
- **Empfohlen**: ein Risiko, aber weniger eilig oder vielleicht anderswo abgedeckt (ufw ist aus, der Anbieter hat aber eine Sicherheitsgruppe).
- **Unklar**: Dem Anmeldekonto fehlen Rechte, oder das System liefert die Angabe nicht. Das heißt nicht, dass alles in Ordnung ist.

Die Prüfung ändert nichts. Der Knopf neben einem Punkt führt dorthin, wo er sich beheben lässt; „Passwörter abschalten“, „root nur mit Schlüssel“ und „Konten sperren“ öffnen die Seite „Ausführen“ mit fertigem Befehl, den Sie prüfen, einreichen und wie üblich genehmigen. Stellen Sie vor dem Abschalten der Passwörter sicher, dass Sie selbst einen funktionierenden Schlüssel haben; das Panel verbindet sich mit Schlüssel oder Zertifikat und ist nicht betroffen.

Die Übersicht zeigt das letzte Ergebnis: Ein Host wird nur dann neu geprüft, wenn jemand die Übersicht öffnet und sein Ergebnis älter als ein Tag ist. Eine Prüfung im Tab „Sicherheit“ aktualisiert die Übersicht sofort.

### Kann Fail2ban mich oder Hostower aussperren?

Auf der Positivliste stehen immer die Loopback-Adressen und die Adresse, von der Hostower verbindet; Hostower meldet sich per Schlüssel an und hinterlässt keine Fehlversuche. Wenn sich Ihre eigene öffentliche IP ändert, tragen Sie die Netze ein, aus denen Sie üblicherweise kommen.

Wurden Sie trotzdem gesperrt: auf der Seite „Netzwerk“ neben der IP auf Entsperren klicken, oder sich von einer anderen Adresse bzw. über die Konsole des Cloud-Anbieters anmelden und ausführen:

```bash
sudo fail2ban-client set sshd unbanip 203.0.113.7
```

Fail2ban ändert Firewall-Regeln, daher sind Installation, Änderungen an den Einstellungen und Entsperren Hochrisiko-Vorgänge (L2): Sie lassen sich nur im Web und mit erneuter Identitätsprüfung genehmigen.

### Wie stelle ich ein, dass ein Host nicht mehr auf Ping antwortet?

Im Tab „Netzwerk“ der Host-Detailseite hat die Firewall-Karte unten eine Zeile „Ping-Antwort“; klicken Sie auf „Nicht mehr antworten“. Geändert werden nur Kernelparameter (keine Antwort auf IPv4- und IPv6-Pings), geschrieben nach `/etc/sysctl.d/90-hostower-ping.conf`, damit es einen Neustart übersteht. Pings vom Host nach außen sind nicht betroffen.

Drei Punkte sind zu beachten: Überwachung, die sich auf Ping stützt (etwa ein Ping-Monitor in Uptime Kuma), hält den Host für offline; Leitungstests anderer Hosts können keine Latenz mehr messen; und abgeschaltet wird nur die Ping-Antwort, offene Ports bleiben scanbar. Wer weniger preisgeben will, lässt in der Firewall nur die benötigten Ports zu. Wurde die Ping-Antwort nicht von Hostower abgeschaltet (eine eigene sysctl-Einstellung), zeigt die Seite das nur an und ändert es nicht.

---

## Vernetzung: Tailscale und WireGuard

### Tailscale oder WireGuard?

Beide bauen verschlüsselte Tunnel zwischen Hosts auf, sodass Dienste nur für den Tunnel statt für das Internet offen sein können. Beide lassen sich im Reiter **Netzwerk** eines Hosts mit einem Klick installieren, konfigurieren und deinstallieren; jede Änderung ist ein Hochrisiko-Vorgang (L2), bei dessen Genehmigung eine erneute Identitätsprüfung nötig ist.

- **WireGuard** braucht keinen Drittanbieter und kaum Ressourcen. Es eignet sich für wenige Hosts, die alle öffentliche Adressen haben. Hostower kann zwei Ihrer Hosts in einem Schritt verbinden, und Smartphones oder Rechner können sich als Peers anschließen.
- **Tailscale** braucht ein Tailscale-Konto und dessen Koordinationsserver. Dafür kommt es automatisch durch NAT, erfordert kein Koppeln Gerät für Gerät und erlaubt es, Geräte per Name zu erreichen. Es eignet sich für Rechner hinter NAT oder viele Geräte.

Beide Karten haben eine **Anleitung**, die Schritt für Schritt hindurchführt.

### Wie verbinde ich zwei Hosts mit WireGuard?

1. Im Reiter **Netzwerk** von A auf der WireGuard-Karte auf **Schnittstelle anlegen** klicken (fehlt WireGuard, wird es dabei installiert). Der Schnittstellenname ist standardmäßig `wg0`; für die Tunneladresse ein privates Netz verwenden (das Panel schlägt eine vor); der Listen-Port ist standardmäßig `51820/udp`. Ist ufw oder firewalld aktiv, lässt sich der Port gleich freigeben; in der Sicherheitsgruppe des Cloud-Anbieters müssen Sie ihn selbst freigeben.
2. Im Reiter **Netzwerk** von B ebenso eine Schnittstelle anlegen, mit einer anderen Adresse aus demselben Netz (haben Sie den Netzwerk-Reiter von A schon angesehen, meidet das Panel die Adresse von A automatisch).
3. An der Schnittstelle von A auf **Anderen Host verbinden** klicken, B und dessen Schnittstelle wählen und beide öffentlichen Adressen eintragen. Liegt eine Seite hinter NAT, nur die andere eintragen. Das ergibt eine Anfrage mit je einem Befehl pro Host, die einmal genehmigt wird.
4. Zeigt der **Letzte Handshake** des Peers eine Uhrzeit, funktioniert es. Danach erreicht A den Host B über dessen Tunneladresse und umgekehrt.

Der private Schlüssel wird auf dem Host selbst erzeugt und in `/etc/wireguard/<Schnittstelle>.key` abgelegt, nur für root lesbar; die Konfiguration liest ihn per `PostUp` aus dieser Datei. Befehle, Anfragen, das Audit-Protokoll und die Seite zeigen nur öffentliche Schlüssel. Die Risikoeinstufung behandelt das gesamte `/etc/wireguard` als Verzeichnis für Zugangsdaten und verweigert das Lesen der Konfigurationen und Schlüssel darin; lesbar sind nur die von Hostower geschriebenen Beschreibungsdateien `.hostower`, und diese enthalten nur Adressen, Ports und die öffentlichen Schlüssel der Peers.

### Wie binde ich ein Smartphone oder einen Rechner an WireGuard an?

1. Den WireGuard-Client auf dem Gerät installieren, einen leeren Tunnel anlegen und dessen öffentlichen Schlüssel kopieren. Den privaten Schlüssel erzeugt der Client; er verlässt das Gerät nie.
2. An der Schnittstelle des Hosts auf **Peer hinzufügen** klicken und diesen öffentlichen Schlüssel eintragen; als erlaubte Adresse die Tunneladresse des Geräts angeben (`/32` für ein Gerät); die öffentliche Adresse leer lassen, denn das Gerät verbindet sich selbst.
3. Den Rest auf dem Gerät nach der Vorlage in der **Anleitung** der Karte ausfüllen (sie enthält bereits den öffentlichen Schlüssel und die Adresse des Hosts).

`AllowedIPs` in der Vorlage leitet nur das Tunnelnetz. Nicht auf `0.0.0.0/0` ändern, um es als Internet-Proxy zu nutzen: WireGuard-Verkehr ist leicht zu erkennen und wird grenzüberschreitend oft identifiziert und gedrosselt.

### Ich habe WireGuard auf dem Host schon selbst eingerichtet. Wird das geändert?

Nein. Selbst geschriebene Konfigurationen in `/etc/wireguard` erscheinen auf der Karte mit der Markierung **Von Hand konfiguriert**: Sie können ihren Status ansehen und sie aktivieren oder deaktivieren, aber Hostower ändert weder ihre Konfiguration noch ihre Peers und liest die privaten Schlüssel darin nicht. Um eine davon über die Seite zu verwalten, legen Sie eine eigene Schnittstelle an (mit anderem Namen und Port). Beim Deinstallieren von WireGuard werden alle Schnittstellen deaktiviert, auch die von Hand konfigurierten.

### Soll WireGuard über IPv4 oder IPv6 verbinden?

Beides geht, sobald beide Hosts eine öffentliche Adresse dieser Art haben. Die Geschwindigkeit kann sich unterscheiden: Zwischen denselben zwei Rechenzentren laufen IPv4 und IPv6 oft über verschiedene Anbieter und Routen, mit unterschiedlicher Latenz und unterschiedlichem Paketverlust.

Der Dialog **Anderen Host verbinden** bietet **Testen, ob IPv4 oder IPv6 besser ist**: Er pingt den anderen Host über jede Adressart 20-mal, vergleicht Paketverlust, durchschnittliche Latenz und Jitter und empfiehlt eine Art; **…-Adressen eintragen** stellt beide öffentlichen Adressen auf diese Art um. Bei bereits verbundenen Hosts testet **Leitung testen** in der Zeile des Peers auch den Tunnel selbst. Das ist nur lesend, braucht keine Genehmigung und dauert etwa zehn Sekunden.

Latenz und Paketverlust spiegeln die Qualität der Route wider, und der Durchsatz folgt meist: Der Weg mit weniger Verlust und Jitter überträgt auch gleichmäßiger. Dass der Tunnel etwas mehr Latenz hat als die direkte Verbindung, liegt an der Verschlüsselung und ist normal.

### Sollte Hostower einen Host über die Tunneladresse erreichen, wenn zwei Hosts per WireGuard verbunden sind?

Nötig ist es nicht, aber empfohlen. Das Panel erreicht den Host dann über den Tunnel, und sein SSH-Port muss nicht mehr ins Internet offen sein (in der Firewall nur das Tunnelnetz freigeben); das nimmt Scannern und Brute-Force-Angriffen ein Ziel.

Ist der Host des Panels mit einem anderen Host verbunden, bietet die Zeile des Peers an der WireGuard-Schnittstelle des Panel-Hosts **… über den Tunnel erreichen**. Das ersetzt die Adresse dieses Hosts durch seine Tunneladresse (der Port bleibt) und verbindet sofort neu, um es zu prüfen; ist der Host nicht erreichbar, wird automatisch die vorherige Adresse wiederhergestellt. Der SSH-Schlüssel des Hosts ist nach Hostname gespeichert, daher braucht ein Adresswechsel keine neue Bestätigung.

Danach erreicht Hostower den Host über diese Schnittstelle, daher bietet die Seite das Deaktivieren oder Löschen der Schnittstelle, das Entfernen dieses Peers und das Deinstallieren von WireGuard nicht mehr an, um sich nicht selbst auszusperren. Um zur öffentlichen Adresse zurückzukehren, bearbeiten Sie die Adresse des Hosts in der Hostliste.

### Kann Hostower sich selbst aussperren?

Erreicht Hostower einen Host über eine WireGuard-Schnittstelle (seine Quelladresse liegt im Netz dieser Schnittstelle oder in den erlaubten Adressen eines Peers), bietet die Seite weder das Deaktivieren oder Löschen dieser Schnittstelle noch das Entfernen oder Ändern dieses Peers noch das Deinstallieren von WireGuard an. Für Tailscale gilt dasselbe: Verbindet sich Hostower über Tailscale, werden Trennen, Abmelden und Deinstallieren nicht angeboten. Um eines davon zu tun, ändern Sie zuerst die Adresse des Hosts in Hostower auf eine, die nicht über den Tunnel läuft.

### Was macht das Deinstallieren von Tailscale?

Es meldet sich zuerst ab und entfernt das Gerät damit aus dem Tailscale-Netz; sind die Server von Tailscale nicht erreichbar, wird dieser Schritt übersprungen, und Sie entfernen das Gerät selbst in der Tailscale-Admin-Konsole. Danach stoppt es den Dienst, deinstalliert das Paket und löscht die bei der Installation hinzugefügte Paketquelle sowie den Zustand dieses Geräts in `/var/lib/tailscale`.

---

## Erweiterter Collector

### Wie lange dauert es, bis die Seite einen installierten Collector anzeigt?

Sobald die Anfrage genehmigt und erfolgreich ausgeführt wurde, verbindet Hostower die Messwerterfassung des Hosts sofort neu, sodass **Erweiterter Collector &lt;Version&gt;** und die Prozessrangliste meist innerhalb von Sekunden erscheinen. Während des Wartens zeigt die Schaltfläche **Wartet auf Genehmigung**, dann **Wird installiert…** und dann **Erfassungsmodus wird umgestellt…**, sodass sie nicht doppelt abgeschickt werden kann. Die Deinstallation funktioniert genauso.

### Wird der erweiterte Collector auf meinen Hosts mit dem Panel aktualisiert?

Standardmäßig wird die Anfrage automatisch gestellt und Sie genehmigen sie; Sie können die Genehmigung auch entfallen lassen. Drei Minuten nach dem Start des Panels (danach alle 6 Stunden) sucht es Online-Hosts, deren Collector-Version von der des Panels abweicht, und fasst sie je CPU-Architektur zu einer Update-Anfrage zusammen (L1, gestellt von „Collector-Auto-Update“); einmal unter **Genehmigungen** genehmigen, und alle werden aktualisiert. Standardmäßig genehmigt es selbst nie etwas. Jeder Host wird pro Version nur einmal angefragt: Abgelehnte Anfragen werden nicht wiederholt, abgelaufene oder fehlgeschlagene nach einem Tag erneut gestellt. Hosts, die gerade offline waren, kommen in der nächsten Runde nach ihrer Rückkehr dazu. Sie können auch selbst über **Auf … aktualisieren** in der Prozesskarte der Hostseite aktualisieren.

Wenn Sie nicht jedes Mal genehmigen möchten, schalten Sie unter **Einstellungen → Sicherheit → Erweiterter Collector** (die Schaltfläche **Auto-Update-Einstellungen** auf der Prozesskarte eines Hosts führt direkt dorthin) das **Collector-Auto-Update** ein (nur Eigentümer, mit Bestätigung vor Ort). Diese Updates laufen dann sofort und werden im Audit als „Collector-Auto-Update“ vermerkt, mit wer den Schalter wann eingeschaltet hat. Nur diese eine Art von Anfrage wird durchgelassen: ein fester Befehl, der den Collector nur auf Hosts ersetzt, auf denen er bereits installiert ist, und das gesendete Programm muss das des laufenden Panels sein (der Kernel berechnet den Hash selbst neu). Alles andere wartet weiterhin auf Genehmigung.

---

## Traffic-Kontingente

### Der Monats-Traffic im Panel weicht vom Anbieter-Panel ab

Die Zahlen auf der Karte „Traffic“ der Host-Seite und in der „Traffic-Rangliste“ der Übersicht stammen aus den kumulierten Zählern der Schnittstellen und werden so gezählt:

- **Nur Uplink-Schnittstellen zählen.** Tunnel wie WireGuard, OpenVPN und Tailscale, Bridges wie `br0` und `vmbr0`, VLAN-Unterschnittstellen wie `eth0.100` und Bond-Mitglieder tragen denselben Traffic und werden nicht doppelt gezählt; virtuelle Schnittstellen wie `lo`, `docker0` und `veth…` sind ausgenommen. Soll nur eine Schnittstelle abgerechnet werden, wählen Sie sie unter „Kontingent festlegen“ bei „Gezählte Schnittstelle“.
- **Tage richten sich nach der Zeitzone des Rechners, auf dem das Panel läuft.** Rechnet der Anbieter in einer anderen Zeitzone ab, können erster und letzter Tag eines Zeitraums um einige Stunden Traffic abweichen.
- **Traffic während einer Verbindungsunterbrechung oder eines Neustarts des Panels wird nachgeholt**; startet der Host neu, fehlen die wenigen Sekunden zwischen der letzten Messung und dem Neustart.
- **Traffic vor der Anbindung an das Panel lässt sich nicht messen.** Tragen Sie unter „Kontingent festlegen“ den vom Anbieter angezeigten Verbrauch dieses Zeitraums ein, dann wird der Zeitraum daran ausgerichtet. Die Angleichung gilt nur für den aktuellen Zeitraum und läuft mit ihm ab; eine Änderung von Abrechnungsart, Schnittstelle oder Rücksetztag löscht sie ebenfalls.

Maßgeblich ist die Rechnung des Anbieters.

### Nach dem Update sind die Netzwerkraten niedriger

Netzwerkraten folgen jetzt derselben Regel wie der Monats-Traffic und zählen nur Uplink-Schnittstellen. Vorher kam der Traffic von Tunneln und Bridges zu dem der physischen Schnittstelle hinzu, derselbe Traffic wurde also doppelt gezählt und die Werte waren zu hoch. Vor dem Update gespeicherte Verläufe nutzen weiterhin die alte Regel.

### Ich habe keine Traffic-Warnung erhalten

Wird eine Warnschwelle (standardmäßig 80 %, 95 % und 100 %) erreicht oder wird das Kontingent beim aktuellen Tempo voraussichtlich überschritten, geht eine Benachrichtigung an die Kanäle, die „Traffic-Warnschwelle erreicht“ und „Traffic-Kontingent wird voraussichtlich überschritten“ abonniert haben; jede Stufe wird pro Zeitraum nur einmal gesendet. Bestehende Kanäle bekommen beim Update beide Häkchen; falls Sie sie entfernt haben, setzen Sie sie unter „Einstellungen → Benachrichtigungen & Bot“ erneut. Die Prognose braucht mindestens einen vollen Tag Daten im Zeitraum.

---

## Ressourcenalarme

### Wann werden Alarme für Festplatte, Speicher und CPU gesendet?

Hostower entscheidet anhand der Messwerte, die es ohnehin erfasst; auf dem Host wird nichts zusätzlich ausgeführt. Die Standard-Warnschwellen sind:

- **Festplatte**: ein Einhängepunkt 5 Minuten lang über 90 %;
- **Speicher**: Auslastung 5 Minuten lang über 90 % (Puffer und Cache zählen nicht als belegt);
- **CPU**: Auslastung 10 Minuten lang über 90 %.

Fällt der Wert zwischendurch einmal unter 90 %, beginnt die Zeitmessung neu. Nach einem Alarm wird dasselbe nicht erneut gemeldet, bis die Auslastung wieder sinkt (Festplatte unter 85 %, Speicher und CPU unter 80 %) und 5 Minuten dort bleibt; dann folgt eine Entwarnung. Solange ein Host offline ist, wird nichts bewertet, und ein Neustart des Panels sendet noch offene Alarme nicht erneut. Die Warnschwellen lassen sich ändern; siehe nächste Frage.

Die Benachrichtigungen gehen an Kanäle, die „Festplatte fast voll“, „Hohe Speicherauslastung“ und „Hohe CPU-Auslastung“ abonniert haben. Bestehende Kanäle bekommen beim Update alle drei Häkchen; entfernen Sie sie unter „Einstellungen → Benachrichtigungen & Bot“, wenn Sie sie nicht möchten.

### Die Warnschwellen sind zu früh oder zu spät. Wie ändere ich sie?

Öffnen Sie unter „Einstellungen → Benachrichtigungen & Bot“ die Karte „Warnschwellen“. Die erste Zeile ist der Standard für alle Hosts ohne eigene Einstellung. Mit „Einzelnen Host einstellen“ verschieben Sie eine einzelne Schwelle nur für diesen Host oder schalten sie mit „Nicht benachrichtigen“ ab (etwa bei einer Maschine, deren CPU ständig ausgelastet ist). Auf der Host-Seite gibt es über den Diagrammen ebenfalls den Knopf „Warnschwellen“.

Einzustellen sind nur Schwelle und Dauer; die Schwelle für die Entwarnung folgt automatisch: 5 % tiefer bei Datenträgern, 10 % tiefer bei Speicher und CPU. Wird eine Schwelle angehoben, gelten bereits gesendete Alarme nicht mehr, und das Überschreiten der neuen Schwelle meldet erneut. Nur der Besitzer kann das ändern, und jede Änderung steht im Audit.

### Wie verhindere ich, dass mich Benachrichtigungen nachts wecken?

Bearbeiten Sie den Kanal, schalten Sie „Ruhezeit“ ein und geben Sie Beginn und Ende an (auch über Mitternacht, etwa 23:00 bis 08:00). In dieser Zeit kommen nur dringende Benachrichtigungen: schwerwiegende wie ein Host, der offline ist, oder eine fehlgeschlagene Ausführung, sowie Anfragen, die auf Genehmigung warten. Alles andere (Host wieder online, Festplatte fast voll usw.) wird gesammelt und danach als eine Zusammenfassung gesendet. Ein Neustart des Panels verliert nichts.

Jeder Kanal hat seine eigene Ruhezeit; das Telefon kann nachts also still bleiben, während die Gruppe weiter alles bekommt. Die Zeiten gelten in der Zeitzone, die beim Speichern in der Oberfläche eingestellt war; das Formular zeigt sie an.

### Wie vermeide ich eine Flut von Alarmen, wenn ich einen Host neu starte oder umziehe?

Öffnen Sie die Seite des Hosts und wählen Sie in der Zeile „Benachrichtigungen“ der Karte „Wartung“ den Knopf „Wartung starten“: 1 Stunde, 4 Stunden, bis morgen früh oder eine eigene Zeit. Bis dahin werden für diesen Host keine Offline-, Ressourcen-, App-, Zertifikats- oder Site-Meldungen gesendet; seine Seite und die Übersicht zeigen „In Wartung“. Die Wartung endet von selbst oder früher mit „Wartung beenden“. Besteht dann noch ein Problem, werden Sie wie gewohnt benachrichtigt.

Genehmigungen, Ausführungsergebnisse, Traffic und Sicherheitsmeldungen wie Anmeldungen sind nicht betroffen. Bei einem Neustart über das Panel gelten automatisch 15 Minuten.

### Die Festplatte ist fast voll. Wie finde ich heraus, was sie füllt, und räume auf?

Öffnen Sie den Tab „Datenträger“ des Hosts (die Benachrichtigung „Festplattenbelegung über 90 %“ führt direkt dorthin).

- **Was Platz belegt**: Gehen Sie die Verzeichnisse Ebene für Ebene durch; ein Klick auf den Namen führt tiefer. Gemessen wird nur diese eine Partition, höchstens gut zwanzig Sekunden lang; ist ein Verzeichnis zu groß, sind die noch nicht berechneten markiert und lassen sich einzeln öffnen.
- **Größte Dateien**: bis zu 30 Dateien über 50 MB auf dieser Partition; ein Klick auf den Namen öffnet das Verzeichnis unter „Dateien“.
- **Kann aufgeräumt werden**: Paket-Cache, alte systemd-Logs (die neuesten 200 MB bleiben), seit 30 Tagen unberührte temporäre Dateien, verwaiste Docker-Images und der Docker-Build-Cache. Ankreuzen und einreichen; ausgeführt wird nach der Genehmigung. Mit temporären Dateien oder Docker-Punkten ist die Anfrage L2, weil Gelöschtes nicht zurückkommt.

Ob sich etwas anderes löschen lässt, beurteilt das Panel nicht, und es gibt keinen Knopf „Dieses Verzeichnis löschen“. Die üblichen Verdächtigen: Ungenutzte Images löschen Sie einzeln auf der Seite „Container“; sehr große `*-json.log` unter `/var/lib/docker/containers/` sind Container-Logs. Geben Sie dem Container eine Obergrenze (`logging.options.max-size` in Compose) und erstellen Sie ihn neu, dann verschwindet auch das alte Log.
Ist das Anmeldekonto weder root noch darf es sudo ohne Passwort, sind manche Verzeichnisse nicht lesbar und die Zahlen zu niedrig.

### Wann werden Erinnerungen zum Zertifikatsablauf gesendet?

Das Panel prüft alle 12 Stunden die Zertifikate auf jedem Host und sendet je eine Erinnerung bei 14, 7, 3 und 1 verbleibenden Tagen sowie einmal nach dem Ablauf; bei einem erneuerten Zertifikat beginnt die Zählung von vorn. Es betrachtet zwei Arten von Zertifikaten:

- **Von certbot verwaltete** (Nginx + Let's Encrypt): Das Panel liest das von certbot gemeldete Ablaufdatum;
- **Übrige HTTPS-Sites** (von Caddy automatisch bezogen oder mit vorhandenem Zertifikat): Das Panel verbindet sich einmal wie ein Besucher mit der Domain der Site und liest das Ablaufdatum des Zertifikats.

Caddy und certbot erneuern normalerweise etwa 30 Tage vor dem Ablauf. Eine Erinnerung bedeutet daher meist, dass die automatische Erneuerung fehlschlägt (DNS-Eintrag geändert, Port 80 blockiert). Nicht geprüft werden: Sites mit einer IP als Adresse, von Caddy selbst signierte Sites, Sites, die nur aus einem privaten Netz oder über Tailscale erreichbar sind, und Sites, die das Panel nicht erreicht.

Erinnerungen gehen an Kanäle, die „Zertifikat läuft bald ab“ abonniert haben. Bestehende Kanäle erhalten das Häkchen beim Upgrade automatisch; ohne abonnierten Kanal findet keine Prüfung statt.

### Kann mich mein Handy sofort informieren, wenn eine Anfrage auf Genehmigung wartet?

Ja. Hostower auf dem Handy oder Rechner öffnen, der die Benachrichtigungen bekommen soll, unter „Einstellungen → Benachrichtigungen & Bot → Kanal hinzufügen“ „Dieses Gerät“ wählen, „Push einschalten“ antippen und die Frage des Browsers mit Zulassen beantworten. Danach erscheint eine Testbenachrichtigung; ist sie zu sehen, funktioniert es.
Ein Tipp auf die Benachrichtigung öffnet die betreffende Anfrage. Sie enthält nur eine Zusammenfassung, genehmigt wird weiterhin auf der Seite. Für mehrere Geräte jedes einmal auf dem Gerät selbst hinzufügen.

- **iPhone und iPad**: zuerst in Safari „Teilen → Zum Home-Bildschirm“ antippen, dann Hostower vom Home-Bildschirm öffnen und dort hinzufügen (iOS 16.4 oder neuer). Hostower auf dem Home-Bildschirm ist von Safari getrennt, beim ersten Mal ist eine neue Anmeldung nötig.
- **Eine HTTPS-Adresse ist Pflicht**, das verlangen die Browser.
- **Es kommt nichts an**: den Grund lesen, der in den Einstellungen unter dem Kanal steht. Chrome und die meisten Android-Browser leiten über den Dienst von Google weiter; ein Handy ohne Zugang zu Google empfängt nichts. Dann Telegram, Feishu, Discord oder E-Mail verwenden. Nach dem Löschen der Websitedaten oder dem Entzug der Berechtigung das Gerät erneut hinzufügen.
- **Wer den Inhalt lesen kann**: Er wird auf dem Panel verschlüsselt, nur dieses Gerät kann ihn entschlüsseln. Der Push-Dienst dazwischen weiß nur, dass es eine Benachrichtigung gibt.

### Werde ich erinnert, bevor ein Host abläuft? Wie werden die Kosten berechnet?

Ja. Tragen Sie im Tab „Überblick“ eines Hosts unter „Anbieter und Kosten“ Anbieter, Ablaufdatum, Zeitraum, Preis und Verlängerungsseite ein (alles optional). Das geht auch bei Hosts aus der Konfigurationsdatei; die Datei bleibt unverändert.

- **Erinnerungen**: Kanäle mit „Host läuft bald ab“ erhalten je eine Nachricht bei 30, 7, 3 und 1 Tag(en) und beim Ablauf; bei monatlicher Verlängerung ab 7 Tagen. Vorhandene Kanäle werden beim Upgrade automatisch dafür angemeldet. Dieselben Hosts erscheinen in der Übersicht unter „Handlungsbedarf“.
- **Nach dem Verlängern**: „Verlängert“ verschiebt das Ablaufdatum um einen Zeitraum. Es ändert nur den Eintrag im Panel und bezahlt nichts. Klicken Sie auch bei automatischer Zahlung darauf, oder ändern Sie das Datum.
- **Kosten**: Die Monatssumme steht unter der Hostliste der Übersicht, je Währung und ohne Umrechnung. Preise pro Quartal, Halbjahr und Jahr werden auf Monate verteilt; „Keine Verlängerung“ zählt nicht mit.

Alles tragen Sie selbst ein: Das Panel fragt nicht beim Anbieter nach und schickt nichts an den Host. Nur der Eigentümer sieht die Angaben; maßgeblich ist das Datum des Rechners, auf dem Hostower läuft. Beim Löschen des Hosts werden sie entfernt.

### Werde ich benachrichtigt, wenn eine App ausfällt?

Ja. Alle 5 Minuten prüft das Panel die aus dem App-Katalog installierten Container-Apps auf jedem Host und meldet „App gestört“, wenn ein Container abgestürzt ist (Exit-Code weder 0 noch 137/143 vom Stoppen), ständig neu startet, seinen eigenen Health-Check nicht besteht oder ganz fehlt.
Gemeldet wird erst, wenn zwei Prüfungen in Folge (etwa 10 Minuten) das Problem zeigen – ein kurzer Neustart oder ein Image-Download stört also nicht. Ist die App danach wieder in Ordnung, kommt „App wieder normal“.

Nicht als Problem gelten: Apps, die du selbst im Panel gestoppt hast, die Zeit, in der eine Anfrage an der App läuft (Start/Stopp, Update, Einstellungen ändern, Deinstallation), alte Instanzen, die schon auf einen anderen Host umgezogen sind, und Kommandozeilen-Tools (kein dauerhafter Container).
Apps auf einem Host, der offline ist, werden nicht geprüft; dafür gibt es eine eigene Meldung.

Meldungen gehen an Kanäle, die „App gestört“ und „App wieder normal“ abonniert haben. Bestehende Kanäle erhalten beide Häkchen beim Upgrade automatisch; ohne abonnierten Kanal findet keine Prüfung statt. Gelesen wird nur der Zustand der Container, nie Logs oder App-Daten.

### Werde ich benachrichtigt, wenn eine Website nicht erreichbar ist?

Ja. Alle 5 Minuten öffnet das Panel die Startseite der Caddy- und Nginx-Sites auf der Seite „Netzwerk“ wie ein gewöhnlicher Besucher. Ist eine Website zweimal in Folge (etwa 10 Minuten) nicht erreichbar, hat sie ein falsches Zertifikat oder liefert sie 5xx (etwa 502), erhalten Sie „Website nicht erreichbar“ und danach „Website wieder erreichbar“. 4xx gilt als in Ordnung, weil viele Websites zuerst eine Anmeldung verlangen. Das letzte Ergebnis und die Antwortzeit stehen unter der Adresse der Website.

Nicht geprüft werden Websites auf einer IP-Adresse, Domains, die auf eine private Adresse zeigen, Hosts, die offline sind, und Websites, deren Prüfung Sie abgeschaltet haben (das Herz in der Zeile der Website). Die Anfrage enthält keine Zugangsdaten, und der Seiteninhalt wird nicht gelesen. Beim Aktualisieren werden beide Meldungen in vorhandenen Kanälen automatisch angehakt; ohne abonnierten Kanal wird nichts geprüft.

### Erfahre ich, wenn sich jemand mit meinem Schlüssel an einem Host anmeldet?

Ja. Alle 10 Minuten liest das Panel das SSH-Anmeldeprotokoll jedes Hosts. Taucht eine bisher unbekannte Adresse auf, sendet es „Host-Anmeldung von neuer Adresse“ mit Host, Konto, Quelle, Authentifizierung und Zeit; „Anmeldungen“ auf der Seite des Hosts markiert sie zudem als „Neue Quelle“.
Waren Sie es nicht, tauschen Sie sofort Schlüssel und Passwort dieses Kontos aus und suchen Sie in `~/.ssh/authorized_keys` nach unbekannten öffentlichen Schlüsseln.

Beim ersten Blick auf einen Host gelten alle vorhandenen Quellen als bekannt, Sie erhalten also keine Flut von Meldungen. Adressen im selben Netz (IPv4 /24, IPv6 /64) zählen als eine Quelle, daher meldet sich ein Heimanschluss mit wechselnder Adresse in der Regel nicht ständig. Verbindungen des Panels und im Panel geöffnete Terminals zählen nicht. Eine Quelle, die 180 Tage nicht auftaucht, wird vergessen und beim nächsten Mal wieder gemeldet.
Das ganze Protokoll lässt sich nur mit root oder sudo ohne Passwort lesen; sonst sind nur Anmeldungen mit geöffnetem Terminal sichtbar. Ohne abonnierten Kanal wird nichts geprüft.

### Wie erfahre ich, wer am Panel angemeldet ist?

„Einstellungen → Sicherheit → Angemeldete Geräte“ zeigt die derzeit angemeldeten Sitzungen: Gerät und Browser, Herkunftsadresse, Anmeldemethode, Zeitpunkt der Anmeldung und letzte Nutzung. Die aktuelle Sitzung ist markiert. Alle anderen lassen sich einzeln abmelden; das wirkt sofort, offene Terminals und Seiten werden innerhalb einer halben Minute getrennt.
Meldet sich ein Gerät oder eine Adresse zum ersten Mal erfolgreich an, wird die Benachrichtigung „Neues Gerät am Panel angemeldet“ verschickt (standardmäßig abonniert). Derselbe Browser auf demselben Betriebssystem gilt als dasselbe Gerät, dasselbe Netz (IPv4 /24, IPv6 /64) als dieselbe Adresse. Was 180 Tage nicht aufgetaucht ist, wird vergessen und beim nächsten Mal wieder gemeldet.
Kommt Ihnen eines unbekannt vor, melden Sie es zuerst ab, ändern Sie dann das Passwort und prüfen Sie Passkeys und Authenticator; im Zweifel nutzen Sie „Alle Sitzungen widerrufen“. Der Gerätename beruht auf den Angaben des Browsers und lässt sich fälschen – er ist nur ein Anhaltspunkt.

### Wie bringe ich die Metriken nach Prometheus oder Grafana?

Gehen Sie zu Einstellungen → Sicherheit → Metrik-Endpunkt und klicken Sie auf Ausstellen (zuvor bestätigen Sie Ihre Identität). Übertragen Sie dann das Token und die darunter angezeigte Konfiguration in die Konfigurationsdatei von Prometheus. Das Token wird nur einmal angezeigt; bei Verlust stellen Sie es neu aus, das alte funktioniert dann sofort nicht mehr.

Das Token kann nur `/metrics` lesen und funktioniert an keinem anderen Endpunkt. Ausgegeben werden Messdaten, die das Panel bereits hat (Online-Status, Systemversion, CPU, Arbeitsspeicher, Datenträger, Netzwerk, Container-Auslastung, Datenverbrauch, Host-Aliase); das Abfragen führt auf keinem Host einen Befehl aus. Höchstens 30 Abfragen pro Minute, das reicht für das übliche Intervall von 15 Sekunden oder einer Minute.

Eine 401 bedeutet, dass das Token falsch ist oder noch keines ausgestellt wurde. Eine 429 bedeutet, dass zu häufig abgefragt wird oder in kurzer Zeit oft ein falsches Token probiert wurde; warten Sie eine Minute.

---

## Speedtest und Leak-Prüfung

### Die Leak-Prüfung meldet bei WebRTC „Der STUN-Port des Panels hat keine Anfrage von diesem Gerät erhalten“. Was tun?

Während der Prüfung öffnet das Panel UDP-Port 3478 für eine Minute und beantwortet die STUN-Anfragen des Browsers; so zeigt sich die öffentliche Adresse, die WebRTC erhält. Kam keine Anfrage an, gibt es zwei Möglichkeiten:

- Der Proxy-Client hat das UDP von WebRTC blockiert. Dann leakt nichts, du kannst es so lassen.
- UDP-Port 3478 des Panels ist von außen nicht erreichbar. Erlaube `3478/udp` in der Firewall des Hosts, auf dem das Panel läuft; läuft das Panel in einem Container, ergänze außerdem `"3478:3478/udp"` unter `ports` in `compose.yaml`. Läuft die Domain des Panels über den Cloudflare-Proxy (orange Wolke), kommt UDP nicht durch und die Prüfung ist nicht möglich.

Die Ausgangsadresse ist die Quelladresse, die das Panel auf der Verbindung sieht: Sie entspricht nur dann dem, was Websites sehen, wenn auch das Panel über den Proxy aufgerufen wird.

### Wie prüfe ich auf DNS-Leaks?

Ein DNS-Leak liegt vor, wenn Ihr Datenverkehr über den Proxy läuft, Namensanfragen aber weiter an den Resolver Ihres lokalen Anbieters gehen, der so sieht, welche Domains Sie besuchen. Damit das Panel das erkennt, muss Ihr Gerät einen Namen abfragen, den nur das Panel beantworten kann; deshalb sind vorab zwei Schritte nötig (nur der Eigentümer):

1. Bei Ihrer Domain einen NS-Eintrag anlegen, der eine eigene Subdomain auf den Hostnamen des Panels zeigen lässt, zum Beispiel `dnscheck.example.com  NS  panel.example.com`.
2. Auf der Seite Geschwindigkeitstest unten in der Karte „Leak-Prüfung für dieses Gerät“ die „DNS-Test-Einstellungen“ öffnen, diese Subdomain eintragen und speichern.

Danach ergänzt „Prüfung starten“ eine DNS-Zeile mit den Resolvern, von denen Ihre Anfragen ausgingen. Während eines Tests öffnet das Panel UDP-Port 53 für eine Minute; geben Sie `53/udp` in der Firewall des Panel-Hosts frei. Läuft das Panel in einem Container, muss der Port zusätzlich veröffentlicht werden; Port 53 des Hosts ist oft vom Resolver-Dienst des Systems belegt, und das Veröffentlichen auf der öffentlichen Adresse vermeidet den Konflikt, zum Beispiel `203.0.113.10:53:53/udp`.

„DNS der Hosts“ in derselben Karte prüft stattdessen einen Host: Das Panel lässt ihn einen zufälligen Namen auflösen (ein rein lesender Befehl) und zeigt, von welchem Resolver die Anfrage ausging.

Dieser Punkt betrachtet den Weg, über den das Gerät selbst Namen auflöst. Öffnet der Browser Seiten über einen HTTP- oder SOCKS-Proxy, löst der Proxy die Namen auf und dieser Weg wird nicht benutzt; im TUN-Modus sollte hier der Resolver auf der Proxy-Seite erscheinen.

---

## Hostower aktualisieren

### Muss ich beim Wechsel von v0.43.0 auf v0.44.0 die Datenbank übertragen?

Normalerweise nicht. Die offiziellen Linux-Pakete und Images enthalten SQLite 3.55.0 in der offiziellen C-Version. Es wird mit dem signierten Programm aktualisiert. Weder ein Datenexport und -import noch eine SQLite-Installation oder ein Update auf dem Host sind nötig. Das Schema bleibt bei 44. Der Wechsel erzeugt daher keinen automatischen Snapshot.

- **Vor dem Update** das Panel stoppen, das gesamte Datenverzeichnis (im Container standardmäßig `/data`) sichern und einen externen Hauptschlüssel separat aufbewahren. `hostower.db-wal` und alle weiteren Dateien behalten. Nur ein Panel darf in diese Datenbank schreiben. Wie gewohnt aktualisieren und die laufende Version unter **Einstellungen** prüfen. `hostower version` zeigt die Version des aufgerufenen Programms und seiner SQLite-Bibliothek.
- **Bei `#`, `?` oder `%HH` (etwa `%20`) im Pfad** kann die Datenbank an einem anderen Ort liegen. Vor dem Update mit der alten Version über `hostower backup` verschlüsselt sichern und `hostower restore` in einem separaten, leeren Verzeichnis ohne Sonderzeichen testen. Fehlt die Datenbank, zuerst das Original suchen. Keine leere Datei anlegen. Findet die neue Version alte Daten, aber keine `hostower.db` am erwarteten Ort, bricht sie die Erstellung ab.
- **Vor der manuellen Rückkehr** Verbindungen zu mehreren Instanzen im neuen Panel auf eine unterstützte Konfiguration zurückstellen. Alte Vorlagen können sie überschreiben. Automatische Updates ausschalten, Panel stoppen und erneut sichern. Nach einem Update über das Panel den gesamten Ordner `update/` aus dem Datenverzeichnis verschieben und aufbewahren. Sonst starten sowohl Host als auch Container möglicherweise wieder die neuere Kopie. Das Programm oder Image v0.43.0 mit denselben Daten und demselben Hauptschlüssel starten. Bei unverändertem Schema ist kein `rollback` nötig.

### Neue Funktionen erscheinen nach einem Update nicht

Hostower ist eine Single-Page-App. Nachdem der Server mit einer neuen Version neu gestartet ist, verbinden sich geöffnete Seiten automatisch neu und **Einstellungen** zeigt die neue Versionsnummer, aber der Code der Seite selbst ist noch der alte. Laden Sie die Seite einmal mit `Ctrl+F5` (`Cmd+Shift+R` auf einem Mac) vollständig neu.

### Das Panel startet nach einem Update nicht, oder ich möchte zu einer älteren Version zurück. Was tun?

Wenn eine neue Version die Datenbankstruktur aktualisieren muss, legt sie zuerst einen Snapshot in `db-snapshots/` im Datenverzeichnis ab (die letzten 3 werden behalten). Lässt sich der Snapshot nicht speichern (etwa weil der Datenträger voll ist), wird nichts aktualisiert und Ihre Daten bleiben unverändert.

- **Sie haben über „Einstellungen → Updates“ aktualisiert und die neue Version startet nicht**: Beim nächsten Start kehrt das Panel automatisch zur vorherigen Version zurück. Hatte die neue Version die Datenbank schon aktualisiert, wird auch der Snapshot zurückgespielt. Der Fehlschlag steht im Audit-Protokoll und wird als Benachrichtigung verschickt. Automatische Updates überspringen diese Version danach; von Hand können Sie es erneut versuchen.
- **Nur wenn eine Schemaänderung das Öffnen der Datenbank in der alten Version verhindert**, den Snapshot vor dem Update wiederherstellen. Das Panel stoppen, zum alten Image oder Programm wechseln und dann die folgenden Befehle ausführen.

```bash
docker compose run --rm hostower rollback              # Snapshots und die jeweilige damalige Version auflisten
docker compose run --rm hostower rollback <Snapshot>    # diesen zurückspielen
```

Die ersetzte Datenbank wird nach `db-snapshots/replaced-<Zeit>/` verschoben und nie gelöscht. Änderungen und Audit-Einträge nach dem Snapshot gibt es nur dort. Löschen Sie sie selbst, sobald Sie sie nicht mehr brauchen.

### Warum zeigt „Einstellungen“ „Für diesen Build ist keine Update-Quelle konfiguriert“?

Automatische Updates funktionieren nur für offizielle Releases, weil sie die Release-Signatur mit dem öffentlichen Release-Schlüssel prüfen. Ein selbst gebautes Binärprogramm hat keinen Release-Schlüssel; aktualisieren Sie es, indem Sie das Binärprogramm oder Image selbst ersetzen.

### Wo ist das Anfangspasswort?

In der Datei `initial-password` im Datenverzeichnis; es wird nie in Protokolle geschrieben. Mit Docker:

```bash
sudo cat data/initial-password   # im Verzeichnis mit der compose.yaml ausführen
```

Ändern Sie nach der Anmeldung so bald wie möglich das Passwort und fügen Sie einen Passkey oder einen Authenticator hinzu. Wenn alle Anmeldemethoden verloren sind, führen Sie auf dem Server `hostower auth reset-password` aus.

### Wie sehe ich, was in einer Terminalsitzung gemacht wurde?

Öffnen Sie unter „Aktivität“ den Eintrag „Interaktives Terminal öffnen“, um die Sitzung abzuspielen: Der Regler lässt sich ziehen, die Geschwindigkeit ändern, und Pausen über 1,5 Sekunden werden verkürzt. Die Aufzeichnung (Format asciicast) lässt sich auch herunterladen und mit `asciinema play` abspielen.

Aufgezeichnet wird nur die Ausgabe des Terminals. Tastatureingaben werden nicht gesondert gespeichert, weil sie Passwörter enthalten können. Ist der Datenträger des Panels voll und die Aufzeichnung nicht schreibbar, wird das Terminal sofort getrennt.

### Wie bewahre ich eine Kopie des Audits auf einer anderen Maschine auf?

Unter Einstellungen → Sicherheit → Audit-Weiterleitung syslog oder Webhook wählen, den Empfänger eintragen, die Identität bestätigen und speichern. Von da an wird jeder Audit-Eintrag auch dorthin gesendet (mit Sequenznummer und Hash). Wird die Maschine des Panels kompromittiert, lässt sich das lokale Audit verändern, die bereits gesendete Kopie nicht.

- **syslog**: als `Host:Port` schreiben und TLS, TCP oder UDP wählen. Nachrichten im Format RFC 5424, der Text ist das JSON des Eintrags.
- **Webhook**: Das Panel sendet per POST `{"source":"hostower","records":[…]}`, höchstens 50 Einträge auf einmal; ein optionaler Token steht im Header `Authorization: Bearer`. Nur eine 2xx-Antwort gilt als empfangen.

Ein nicht erreichbarer Empfänger beeinträchtigt das Panel nicht: Die Einträge sammeln sich und werden danach der Reihe nach gesendet (derselbe Eintrag kann zweimal ankommen; anhand von `seq` deduplizieren). Gesendet werden nur Einträge ab dem Einschalten, nie die Historie. UDP, TCP und `http://` sind unverschlüsselt und nur im internen Netz oder durch einen Tunnel zu verwenden.

### Wie vermeide ich langlebige Schlüssel auf meinen Hosts? (Kurzlebige SSH-Zertifikate)

Klicken Sie im Tab „Netzwerk“ des Hosts auf der Karte „SSH-Anmeldung“ auf „Kurzlebige Zertifikate einschalten“. Das ist eine Anfrage, die Sie genehmigen: Sie schreibt den öffentlichen Schlüssel des Signaturschlüssels des Panels (CA) auf den Host und lässt sshd ihm vertrauen. Danach signiert das Panel bei jeder Anmeldung an diesem Host ein Zertifikat, das 5 Minuten gilt, und verwirft es anschließend.

- Klicken Sie nach Ausführung der Anfrage auf „Neu verbinden“; die Karte zeigt „Kurzlebiges Zertifikat“, wenn es verwendet wird. Steht dort, dass die Anmeldung noch den Schlüssel nutzte, wird daneben angezeigt, warum das Zertifikat nicht akzeptiert wurde.
- Das Panel kann sich nicht aussperren: Wird das Zertifikat nicht akzeptiert, fällt es auf den alten Schlüssel zurück.
- Sobald das Zertifikat verwendet wird, können Sie mit „Alten Schlüssel entfernen“ den Schlüssel aus `authorized_keys` des Hosts löschen; lassen Sie ihn stehen, wenn Sie eine Rückfallmöglichkeit möchten. Nach dem Entfernen ist der Signaturschlüssel des Panels der einzige Zugang zu diesem Host – er liegt im Datenverzeichnis, sichern Sie es.
- Voraussetzungen: OpenSSH 8.2 oder neuer auf dem Host, ein Anmeldekonto, das root ist oder sudo ohne Passwort hat, und eine genaue Uhr. Der Host, auf dem das Panel selbst läuft, nutzt kein SSH und kann dies nicht verwenden.
- Zum Ausschalten klicken Sie auf „Kurzlebige Zertifikate ausschalten“. Das Panel schaltet erst wirklich ab, nachdem eine Anmeldung mit dem Schlüssel gelungen ist.

### Ein Dienst startet nicht. Wie sehe ich den Grund und starte ihn im Panel neu?

Öffnen Sie den Tab „Dienste“ des Hosts. Fehlgeschlagene stehen oben; ein Klick auf den Namen zeigt den Grund des Beendens, den Verbrauch und die letzten 200 Logzeilen, ganz ohne Terminal.
Starten, Stoppen, Neustarten und der Schalter für den Start beim Booten erzeugen jeweils eine Anfrage, die wie alles andere nach der Genehmigung läuft. Danach aktualisiert sich die Seite zweimal von selbst, weil manche Dienste erst ein, zwei Sekunden nach dem Start aussteigen.

- **Dienste, mit denen Sie sich aussperren können**: Bei SSH, Netzwerk, Firewall, privaten Tunneln, der Container-Engine und dem Panel selbst werden vor Stopp oder Neustart die Folgen erklärt, und die Anfrage ist L2, Sie bestätigen also an Ort und Stelle Ihre Identität.
- **„Bei Bedarf“**: Ein solcher Dienst hat keine Boot-Einstellung, weil ein anderer Dienst, ein Timer oder ein Socket ihn startet; deshalb gibt es keinen Schalter.
- **Log leer oder unvollständig**: Um alle Logs zu lesen, braucht das Anmeldekonto sudo ohne Passwort (oder die Gruppe `systemd-journal`).
- **Gar keine Liste**: Unterstützt wird nur systemd. Systeme mit OpenRC wie Alpine sagen das; dort hilft das Terminal.

### Wie aktualisiere ich Systempakete oder starte einen Host über das Panel neu?

Die Karte **Wartung** in der **Übersicht** des Hosts prüft den Host mit einem schreibgeschützten Befehl, ohne dass Sie sich am Server anmelden müssen:

- **Anmeldekonto**: ob es root ist, sudo ohne Passwort hat und in der Gruppe docker ist.
- **Hostname**: ob er auflösbar ist. Wenn nicht, meldet sudo jedes Mal `unable to resolve host`. **[Beheben]** trägt ihn in `/etc/hosts` (`127.0.1.1`) ein; die Anfrage ist L1.
- **Systemupdates**: wie viele Pakete aktualisiert werden können und wie viele davon Sicherheitsupdates sind; die Liste lässt sich aufklappen. **[Aktualisieren]** frischt die Paketlisten auf und aktualisiert dann alles (apt `full-upgrade`, dnf `upgrade`) und behält dabei geänderte Konfigurationsdateien des Hosts bei; die Anfrage ist L1. Unterstützt werden apt und dnf.
- **Neustart**: ob das System einen Neustart verlangt und welche Pakete ihn verlangt haben (`/run/reboot-required` unter Debian und Ubuntu). **[Neustart]** stellt eine L2-Anfrage; der Neustart beginnt eine Minute nach der Freigabe (`shutdown -r +1`).

Alle Aktionen setzen voraus, dass das Anmeldekonto root ist oder sudo ohne Passwort hat. Jede erzeugt eine Anfrage, und bei der Freigabe sehen Sie den genauen Befehl. Bei Hosts mit Sensibilität **Hoch** steigt die Stufe um eine weitere.

### Wie sichert sich das Panel automatisch selbst?

Schalten Sie es unter „Einstellungen → Panel → Automatische Sicherung“ ein: Passphrase (mindestens 12 Zeichen), Uhrzeit und Anzahl der Sicherungen festlegen und beim Speichern einmal die Identität bestätigen. Danach sichert sich das Panel täglich nach `panel-backups/` im Datenverzeichnis und liest jede Datei zur Prüfung noch einmal ein. Mit „Jetzt sichern“ geht es auch jederzeit von Hand. Eine Sicherung enthält Datenbank, Hauptschlüssel, Audit und Terminal-Aufzeichnungen, im selben Dateiformat wie `hostower backup` auf der Kommandozeile.

- **Notieren Sie die Passphrase außerhalb des Panels.** Das Panel speichert sie verschlüsselt, nutzt sie nur zum Sichern und zeigt sie nie wieder an. Geht sie verloren, lassen sich die Sicherungen nicht wiederherstellen. Nach einer Änderung brauchen frühere Sicherungen weiterhin die alte.
- **Kopieren Sie die Dateien selbst an einen anderen Ort.** Sie liegen auf derselben Maschine wie das Panel und gehen mit ihr verloren. Sie enthalten den Hauptschlüssel und lassen sich deshalb nicht über die Webseite herunterladen; holen Sie sie auf dem Server:

```bash
docker compose cp hostower:/data/panel-backups ./panel-backups      # Container-Installation: im Verzeichnis mit compose.yaml ausführen
sudo cp -r /var/lib/hostower/panel-backups ./                       # Binärdatei direkt: Ihr eigenes Datenverzeichnis einsetzen
```

- **Wiederhergestellt wird auf der Kommandozeile** mit `hostower restore`; siehe nächste Frage.
- Schlägt eine automatische Sicherung fehl, kommt eine Benachrichtigung („Panel-Sicherung fehlgeschlagen“, standardmäßig abonniert), und die Einstellungsseite nennt den Grund. Reicht der freie Platz nicht, wird nichts geschrieben.
- War das Panel zur geplanten Zeit aus, holt es die Sicherung nach dem nächsten Start nach.
- **Die Anzahl lässt sich jederzeit ändern** (1 bis 60). Verringern Sie sie, werden ältere automatische Sicherungen gleich beim Speichern gelöscht; auf der Kommandozeile erstellte werden nie automatisch aufgeräumt.
- **Nicht mehr benötigte Sicherungen löschen Sie direkt in der Liste**, auch auf der Kommandozeile erstellte. Vorher bestätigen Sie einmal Ihre Identität; gelöschte Sicherungen lassen sich nicht zurückholen.

### Wie sichere ich das Panel oder ziehe es auf eine andere Maschine um?

Führen Sie auf dem Server `hostower backup` aus und geben Sie auf Nachfrage zweimal eine Passphrase ein (mindestens 10 Zeichen; die Eingabe wird nicht angezeigt):

```bash
docker compose exec hostower hostower backup        # bei einer Container-Installation im Verzeichnis mit compose.yaml ausführen
sudo -u hostower HOSTOWER_DATA=/var/lib/hostower hostower backup   # beim direkten Ausführen der Binärdatei das eigene Datenverzeichnis einsetzen
```

Das Panel läuft dabei weiter. Die Sicherungsdatei wird standardmäßig nach `panel-backups/` im Datenverzeichnis geschrieben (`-o` wählt einen anderen Ort) und enthält die Datenbank, den Hauptschlüssel, die Dateikopie und die Archive des Audits sowie Terminal-Aufzeichnungen; mit `--no-recordings` bleiben die Aufzeichnungen draußen. Die gesamte Datei ist mit der Passphrase verschlüsselt, die nirgends gespeichert wird: **Geht sie verloren, lässt sich die Sicherung nicht wiederherstellen**. Sicherungsdatei plus Passphrase entsprechen sämtlichen Host-Zugangsdaten, bewahren Sie beides getrennt auf.

Umzug auf eine neue Maschine: Installieren Sie dort dieselbe oder eine neuere Version, **starten Sie sie noch nicht** (oder stoppen Sie sie zuerst), kopieren Sie die Sicherungsdatei hinüber und führen Sie dann aus:

```bash
hostower restore hostower-20261201-030000.htbk
```

Enthält das Datenverzeichnis bereits Daten, verweigert der Befehl; mit `--force` geht es weiter, und die vorhandenen Daten werden in ein Verzeichnis `pre-restore-<Zeit>` verschoben statt gelöscht. Starten Sie das Panel, wenn die Wiederherstellung abgeschlossen ist. Eine Sicherung aus einer neueren Version lässt sich nicht wiederherstellen; aktualisieren Sie zuerst das Programm.

Ändert sich die Zugriffsadresse (Domain), sind Passkeys an die alte Domain gebunden: Melden Sie sich mit dem Passwort an und fügen Sie sie erneut hinzu. An den verwalteten Hosts ändert sich nichts; SSH-Zugangsdaten und Host-Schlüssel sind in der Sicherung enthalten.

Für geplante Sicherungen per Skript legen Sie die Passphrase in eine Datei, die nur Sie lesen können, und geben sie mit `--passphrase-file` an. Jede Sicherung und jede Wiederherstellung wird im Audit festgehalten.
