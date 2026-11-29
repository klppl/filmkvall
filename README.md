# Filmkväll

**Movie night for two, without the 40-minute scroll.**

Each of you secretly ranks the films you want to see. Filmkväll merges the two
lists into a board of 50 golden tiles. On movie night you scratch one, and that's
what you're watching.

![The scratch board](docs/screenshots/bradet.jpg)

## Why it's fun

- **Secret lists.** Neither of you sees the other's picks, or even whether they're done.
- **Fair merge.** Films you both picked go straight on the board. For every shared film
  you each propose a new one, and a coin flip decides who gets the slot.
- **Real scratch cards.** Scratch with a finger or the mouse, or hit *Slumpa* to let fate pick.
- **Everything you need to press play.** Ratings from IMDb, Rotten Tomatoes, Metacritic
  and Letterboxd, Swedish streaming services, the trailer, and who picked it.
- **A way out.** Not feeling it? Swap the film for a reserve (*bubblare*), and it gets
  shuffled back under a tile.
- **Blind ratings.** Rate what you've watched from 1 to 10. Scores stay hidden until you've both voted.

| Scratch | The details |
|---|---|
| ![Scratching a tile](docs/screenshots/skrapa.jpg) | ![Film details with ratings and streaming](docs/screenshots/detalj.jpg) |
| **Build your list** | **The draw** |
| ![Building a private list](docs/screenshots/samla.jpg) | ![Reconciliation and coin flips](docs/screenshots/avstamning.jpg) |
| **Seen films** | **On your phone** |
| ![Blind ratings](docs/screenshots/sedda.jpg) | <img src="docs/screenshots/mobil.jpg" alt="Board on mobile" width="300"> |

## Run it

A multi-arch image (`amd64`, `arm64`) is published at `ghcr.io/klppl/filmkvall`. It's a
private package, so log in once with a GitHub token that has `read:packages`:
`docker login ghcr.io -u <github-user>`.

```yaml
services:
  filmkvall:
    image: ghcr.io/klppl/filmkvall:latest   # or pin a release, e.g. :v0.1.0
    container_name: filmkvall
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      TMDB_API_KEY: ${TMDB_API_KEY}          # required for search
      MDBLIST_API_KEY: ${MDBLIST_API_KEY:-}  # optional, ratings
      USER1_NAME: Alexander
      USER2_NAME: Malin
      COOKIE_SECURE: "false"                 # "true" behind an HTTPS proxy
    volumes:
      - filmkvall-data:/data

volumes:
  filmkvall-data:
```

Put the keys in a `.env` next to it (see `.env.example`), then `docker compose up -d`.
This works as a Dockge stack too. To update, run `docker compose pull && docker compose up -d`.
To build from source instead, run `docker compose up -d --build` in this repo.

On the first visit, each person picks their name and sets a password. There's no admin.

### API keys

- **TMDB** (required): themoviedb.org → Settings → API. Either the v3 key or the v4 read token works.
- **MDBList** (optional, ratings): mdblist.com → Preferences → API key. If it's missing, ratings are left out.

### Configuration

| Variable | Default | |
|---|---|---|
| `TMDB_API_KEY` | – | v3 key or v4 read token |
| `MDBLIST_API_KEY` | – | optional |
| `USER1_NAME` / `USER2_NAME` | `Alexander` / `Malin` | the two fixed user slots |
| `COOKIE_SECURE` | `false` | `true` behind HTTPS |
| `DATA_DIR` | `./data` (`/data` in Docker) | SQLite database + poster cache |
| `PORT` | `8080` | |

The container runs as uid 65532. If you bind-mount a host folder, `chown 65532` it first.
To back up the data, stop the stack and tar the `/data` volume.

## Development

A single Go binary (Go 1.27+) with SQLite (no CGO) and vanilla JS, all embedded.

```sh
go test ./...
go run ./cmd/devfake &   # fake TMDB + MDBList on :8090, no keys needed
TMDB_API_KEY=dev TMDB_BASE_URL=http://localhost:8090/3 TMDB_IMAGE_URL=http://localhost:8090/t/p \
MDBLIST_API_KEY=dev MDBLIST_BASE_URL=http://localhost:8090/mdb go run ./cmd/filmkvall
```

The film behind each tile never reaches the browser until it's scratched. A
no-leak test covers every endpoint in every phase.
