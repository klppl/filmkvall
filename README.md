# Filmkväll

[![License: Lagom](https://img.shields.io/badge/license-lagom-9E2B25)](LICENSE)

**Filmkväll för två, utan 40 minuters scrollande.**

Ni gör varsin hemlig topplista. Appen slår ihop dem till ett skrapbräde med 50 filmer.
På filmkvällen skrapar ni fram en, och det är den ni ser.

![Skrapbrädet](docs/screenshots/bradet.jpg)

- **Hemliga listor.** Ingen ser den andras val.
- **Rättvis lottning.** Gemensamma filmer går direkt in. Resten avgörs med lottdragning.
- **Skrapa på riktigt.** Med fingret eller musen, eller tryck *Slumpa*.
- **Allt inför kvällen.** Betyg, svenska streamingtjänster, trailer och vem som valde filmen.
- **Byt ut.** Inte sugen? Ta en bubblare i stället.
- **Flera bräden.** Ett med partnern, ett med kompisarna. Varje bräde har egna listor, lottning och bubblare, och kan ha egen storlek (10–100 filmer), genrelås och genrekrav.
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
      USER1_NAME: Alexander
      USER2_NAME: Malin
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

Vid första besöket väljer var och en sitt namn och sätter ett lösenord.

## Inställningar

| Variabel | Standard | |
|---|---|---|
| `TMDB_API_KEY` | – | krävs, från themoviedb.org |
| `MDBLIST_API_KEY` | – | valfri, för betyg, från mdblist.com |
| `USER1_NAME` / `USER2_NAME` | `Alexander` / `Malin` | standardnamn som kan ändras i appen |
| `COOKIE_SECURE` | `false` | `true` bakom HTTPS |
| `ADMIN_USERNAME` | — | Användarnamn för det separata adminkontot på `/admin`. Båda adminvärdena måste anges för att aktivera sidan. |
| `ADMIN_PASSWORD` | — | Lösenord för adminkontot. Lägg värdet i `.env`. |
| `DATA_DIR` | `/data` | databas och affischer |
| `PORT` | `8080` | |

## Utveckling

Go 1.27+. Utan nycklar, mot en låtsas-TMDB:

```sh
go run ./cmd/devfake &
TMDB_API_KEY=dev TMDB_BASE_URL=http://localhost:8090/3 TMDB_IMAGE_URL=http://localhost:8090/t/p \
MDBLIST_API_KEY=dev MDBLIST_BASE_URL=http://localhost:8090/mdb go run ./cmd/filmkvall
```

## Licens

[Lagom](LICENSE).
