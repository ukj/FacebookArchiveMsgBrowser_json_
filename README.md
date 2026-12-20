# fbMessages — Facebooki sõnumite arhiivi lehitseja ja otsing

[LAADI PROGRAMM ALLA](https://github.com/ukj/FacebookArchiveMsgBrowser_json_/releases/tag/v2.0)

Kohalik veebipõhine rakendus Facebooki JSON-ekspordi sõnumite sirvimiseks, otsimiseks ja tekstifailiks salvestamiseks.
Kirjutatud puhtas Go standardteegis (ilma väliste sõltuvusteta) — üksik käivitatav fail, mis avab kasutajaliidese brauseris ja sulgub vahelehe sulgemisel automaatselt.

---

## Võimalused

- **Töötab 100% kohalikult** (`127.0.0.1`) — ühtegi sõnumit ega faili internetti ei saadeta.
- **Kaust ja ZIP-tugi** — loeb nii lahtipakitud `your_facebook_activity/messages` (ja vanemaid `messages/`) kaustu kui ka otse Facebooki `.zip` arhiivi.
- **Veebiliideses arhiivi valija** (`/allikas`) — kui arhiiv ei asu programmi kõrval, ilmub hoiatus ja sisseehitatud kaustasirvija (kiirlinkidega nt *Allalaadimised*, *Kodu*, *Töölaud*).
- **Kuupõhine sirvimine** — tühja otsisõnaga kuvatakse vestlust ühe kuu kaupa (alates vanimast kuust), et ka kümnete tuhandete sõnumitega vestlused avaneksid kiiresti.
- **Otsing koos kontekstiga** — otsib kogu vestlusest (sh jagatud linkidest) ning kuvab iga vaste ümber 0–20 eelnevat ja järgnevat sõnumit.
- **Kodeeringu parandus** — parandab automaatselt Facebooki JSON-ekspordile omase UTF-8 kodeeringuvea (`õäöü`, emojid).
- **Meedia ja tekstieksport** — kuvab vestluses olevaid fotosid, videoid ja linke ning salvestab avatud vestluse loetava tekstifailina kausta `plaintext/`.
- **Automaatne sulgemine** — brauseri vahelehe sulgemisel sulgub kohalik taustaserver ~10 sekundi pärast.
- **Sisseehitatud Abi leht** (`/abi`) — juhised programmi ja arhiivi paigutamiseks ning liigutamiseks.

---

## Kasutamine

1. Laadi Facebookist alla oma andmete eksport **JSON** vormingus.
2. **Soovitatav paigutus:** tõsta `fbMessages` (Windowsis `fbMessages.exe`) samasse kausta, kus asub lahtipakitud kaust `your_facebook_activity` (või Facebooki `.zip` arhiiv), ja käivita programm topeltklõpsuga.
3. **Kui failid asuvad eraldi** (nt kaustas *Allalaadimised*): käivita `fbMessages` ja vali avanevast veebiliidesest arhiivi asukoht. Arhiivi kausta või `.zip` faili saab anda ette ka käsurea argumendina (või Windowsis programmi ikoonile lohistades).

> **Nõuanne:** lahtipakitud kaust on parim valik, kui soovid vaadata ja kerida videoid, pääseda ligi eraldi pildifailidele või kui Facebook jagas ekspordi mitmeks `.zip` failiks.

---

## Arendamine ja käivitamine

Eeldus: **Go** (vt versiooni failist `go.mod`). Väliseid pakette pole vaja.

```bash
# Käivitamine lähtekoodist
go run .

# Binaari ehitamine praegusele platvormile
go build .

# Paigaldamine $GOPATH/bin (nt ~/go/bin/fbMessages)
go install .

# Testide ja kontrolli käivitamine
go vet ./...
go test -v ./...
```

---

## Ristkompileerimine teistele platvormidele

Kuna rakendus kasutab ainult Go standardteeki ja manustab HTML/CSS/JS failid `//go:embed` abil binaari sisse, saab eri platvormidele kompileerida ühe käsuga:

### Windows (64-bit)
```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o fbMessages.exe .
```
Kui soovid Windowsis peita konsooliakna:
```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -H=windowsgui" -o fbMessages.exe .
```

### macOS
```bash
# Apple Silicon (M1/M2/M3/M4)
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o fbMessages-mac-arm64 .

# Intel
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o fbMessages-mac-amd64 .
```

### Linux
```bash
# x86_64
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o fbMessages-linux-amd64 .

# ARM64 (nt Raspberry Pi)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o fbMessages-linux-arm64 .
```

---

## PHP versioon (`index.php`)

Hoidlas on alles ka algne ühefaililine **PHP 8.3+** veebiversioon (`index.php`), mida saab kasutada tavalises veebiserveris (nt XAMPP/Apache) Facebooki lahtipakitud arhiivi kaustas. See toetab samuti kuupõhist sirvimist, kontekstiga otsingut ja `plaintext/` eksporti.

---

## Projekti struktuur

```text
.
├── main.go                       # Serveri käivitus, brauseri avamine ja signaalide käsitlus
├── watchdog.go                   # Jõudeaja taimer (IdleWatchdog) ja brauseri käivitaja
├── internal/
│   ├── model/
│   │   ├── messages.go           # Andmemudelid, UTF-8 parandus, otsing ja kuude grupeerimine
│   │   ├── store.go              # Kausta- ja ZIP-arhiivi lugemine, plaintext eksport, turvaline meedia
│   │   └── browser.go            # Failisüsteemi sirvija veebiliidese allikavalijale
│   ├── controller/
│   │   └── controller.go         # HTTP marsruudid (/, /allikas, /abi, /poll, /media/, /static/)
│   └── view/
│       ├── renderer.go           # Manustatud mallid ja staatilised failid (go:embed)
│       ├── templates/            # HTML5 mallid (index, picker, source, help)
│       └── static/               # CSS (:root muutujatega) ja Vanilla JS
├── index.php                     # Iseseisev PHP versioon
└── go.mod
```
