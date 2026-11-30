# Filmkväll

[![License: Lagom](https://img.shields.io/badge/license-lagom-9E2B25)](LICENSE)

**Filmkväll för två, utan 40 minuters scrollande.**

Ni gör varsin hemlig topplista. Appen slår ihop dem till ett skrapbräde med 50 filmer.
På filmkvällen skrapar ni fram en, och det är den ni ser.

![Skrapbrädet](docs/screenshots/bradet.jpg)

- **Hemliga listor.** Du och din filmkompis ser inte varandras listor.
- **Rättvis lottning.** Gemensamma filmer går direkt in. Resten avgörs med lottdragning.
- **Skrapa på riktigt.** Med fingret eller musen, eller tryck *Slumpa*.
- **Allt inför kvällen.** Betyg, svenska streamingtjänster, trailer och vem som valde filmen.
- **Byt ut.** Inte rätt film ikväll? Ta en reserv i stället.
- **Flera bräden.** Ett med partnern, ett med kompisarna. Varje bräde har egna listor, lottning och reserver, och kan ha egen storlek (10–100 filmer), genrelås och genrekrav.
- **Bjud in med länk eller QR-kod.** Den som skapar ett bräde får en inbjudan att skicka till sin filmkompis.
- **Blinda betyg.** Era betyg syns först när båda har röstat.

| | |
|---|---|
| ![Skrapa](docs/screenshots/skrapa.jpg) | ![Detaljvy](docs/screenshots/detalj.jpg) |
| ![Min lista](docs/screenshots/samla.jpg) | ![Lottning](docs/screenshots/avstamning.jpg) |
| ![Sedda filmer](docs/screenshots/sedda.jpg) | <img src="docs/screenshots/mobil.jpg" alt="Mobil" width="300"> |

## Kom igång

Imagen `ghcr.io/klppl/filmkvall` finns för `amd64` och `arm64`.

```yaml
services:
  filmkvall:
    image: ghcr.io/klppl/filmkvall:latest
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      TMDB_API_KEY: ${TMDB_API_KEY}
      MDBLIST_API_KEY: ${MDBLIST_API_KEY:-}
      PUBLIC_URL: https://film.example.se
      SIGNUP: invite           # invite | open | closed
      COOKIE_SECURE: "false"   # "true" bakom HTTPS
      ADMIN_USERNAME: ${ADMIN_USERNAME:-}
      ADMIN_PASSWORD: ${ADMIN_PASSWORD:-}
    volumes:
      - filmkvall-data:/data

volumes:
  filmkvall-data:
```

Lägg nycklarna i en `.env` (se `.env.example`) och kör `docker compose up -d`.
Uppdatera med `docker compose pull && docker compose up -d`.

Var och en skapar ett konto på `/registrera`. Med `SIGNUP=invite` behövs en registreringskod
(skapas i `/admin`) eller en brädinbjudan. Glömt lösenord återställs av administratören i `/admin`.

## Inställningar

| Variabel | Standard | |
|---|---|---|
| `TMDB_API_KEY` | – | krävs, från themoviedb.org |
| `MDBLIST_API_KEY` | – | valfri, för betyg, från mdblist.com |
| `PUBLIC_URL` | – | publik adress för länkar och QR-koder, krävs med `magiclink` |
| `SIGNUP` | `invite` | `invite`: kod eller brädinbjudan, `open`: alla, `closed`: bara admin skapar konton |
| `AUTH_MODE` | `password` | hur man loggar in, se nedan |
| `RESEND_API_KEY` | – | krävs med `magiclink` |
| `MAIL_FROM` | – | verifierad avsändare hos Resend, krävs med `magiclink` |
| `COOKIE_SECURE` | `false` | `true` bakom HTTPS |
| `ADMIN_USERNAME` / `ADMIN_PASSWORD` | – | aktiverar `/admin`: konton, återställning och registreringskoder |
| `DATA_DIR` | `/data` | databas och affischer |
| `PORT` | `8080` | |

Inloggning (`AUTH_MODE`):

- `password`: användarnamn och lösenord. Passar en egen installation.
- `link`: varje konto får en hemlig personlig länk (`/in/…`) som loggar in. Ingen e-post, inget lösenord.
  Länken visas en gång och måste sparas. Tappad länk eller konton från `password`: admin återställer och får en ny länk.
- `magiclink`: man anger sin e-post och får en engångslänk via Resend. Kräver `RESEND_API_KEY`, `MAIL_FROM` och `PUBLIC_URL`.

## Utveckling

Go 1.27+. Utan nycklar, mot en låtsas-TMDB:

```sh
go run ./cmd/devfake &
TMDB_API_KEY=dev TMDB_BASE_URL=http://localhost:8090/3 TMDB_IMAGE_URL=http://localhost:8090/t/p \
MDBLIST_API_KEY=dev MDBLIST_BASE_URL=http://localhost:8090/mdb SIGNUP=open go run ./cmd/filmkvall
```

## Licens

[Lagom](LICENSE).
