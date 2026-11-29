# Filmkväll

A private movie-night app for two people. Each of you builds a secret ranked
watchlist, the app reconciles the two lists into a board of 50 films, and on
movie night you scratch a hidden tile to see what you're watching.

The name is a placeholder: change `AppName` in `internal/config/config.go`.

## How it works

1. **Samla (collect).** Each person searches TMDB and builds a private, ranked
   list (drag and drop). The top 25 are your main picks; anything below becomes
   a secret *bubblare* (reserve). You can lock once you have 25. Locking is final.
   Nothing about the other list is visible, not even whether they have locked.
2. **Avstämning (reconciliation).** When both have locked, films on both main
   lists go on the board once ("chosen by both") and you both see which ones.
   For N shared films there are N open slots. Each person proposes N new films
   (hidden from the other until both submit). Per slot the server draws a
   winner with `crypto/rand`; the loser becomes a bubblare. Identical proposals
   are simply chosen. A proposal already on the board is rejected with "Den finns
   redan i potten" without saying whose it was. If both proposals for a slot
   ended up on the board via earlier slots, that slot is reopened for another round.
   Afterwards the remaining candidates from both lists join a shared bubblare
   pool (deduped).
3. **Skrapbrädet (the board).** 50 shuffled tiles show only a genre icon. The
   client gets just an opaque tile id, the icon and a revealed flag; the film
   comes from `POST /api/board/tiles/{id}/reveal`. Scratch any tile, or press
   *Slumpa* for a random one. Revealed tiles open a detail sheet with ratings
   (MDBList), Swedish streaming providers, trailer and "valdes av" (can be
   turned off).
4. **Byt ut (swap).** Don't want the film you scratched? Pick a bubblare (or
   randomise one). It becomes *kvällens film*, and the rejected film is covered
   again and reshuffled among the hidden tiles. The board stays at 50, and a log
   records each swap.
5. **Sedda filmer.** Mark a film as seen and rate it 1–10. Each score stays
   private until both of you have rated.

## API keys

- **TMDB** (required for search): create an account at themoviedb.org →
  Settings → API. Either the *API Key* (v3) or the *API Read Access Token* (v4)
  works in `TMDB_API_KEY`.
- **MDBList** (optional, ratings): mdblist.com → Preferences → API key, in
  `MDBLIST_API_KEY`. If it's missing or down, ratings are simply left out.

The app starts without keys. Search then shows a clear error message.

## Run the prebuilt image (server)

A multi-arch image (`linux/amd64`, `linux/arm64`) is published to GitHub
Container Registry as `ghcr.io/klppl/filmkvall`. The package is private, so log
in once on the server with a GitHub token that has `read:packages`:

```sh
docker login ghcr.io -u <github-user>
```

Save this as `docker-compose.yml` next to a `.env` (see `.env.example`), then
run `docker compose up -d`. It works as a Dockge stack too:

```yaml
services:
  filmkvall:
    image: ghcr.io/klppl/filmkvall:latest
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

To update: `docker compose pull && docker compose up -d`.

## Build and run with Docker Compose (from source)

```sh
cp .env.example .env        # fill in TMDB_API_KEY (and MDBLIST_API_KEY)
docker compose up -d --build
# open http://<server>:8080
```

Data (SQLite database plus cached posters) lives in the `filmkvall-data` volume
at `/data`. The container runs as a non-root user (uid 65532). If you bind-mount
a host folder instead of the named volume, `chown 65532 <folder>` it first.
Behind an HTTPS reverse proxy, set `COOKIE_SECURE=true`.

Backup (the volume is named `<compose project>_filmkvall-data`, see `docker volume ls`): `docker compose stop && docker run --rm -v <project>_filmkvall-data:/d -v "$PWD":/b alpine tar czf /b/filmkvall-backup.tgz -C /d .`

## Run locally (Go 1.27+)

```sh
TMDB_API_KEY=... go run ./cmd/filmkvall    # http://localhost:8080, data in ./data
```

To develop without real keys, run the fake TMDB/MDBList server (150 invented
films with generated posters):

```sh
go run ./cmd/devfake &                     # :8090
TMDB_API_KEY=dev TMDB_BASE_URL=http://localhost:8090/3 TMDB_IMAGE_URL=http://localhost:8090/t/p \
MDBLIST_API_KEY=dev MDBLIST_BASE_URL=http://localhost:8090/mdb go run ./cmd/filmkvall
```

## Configuration

| Variable | Default | |
|---|---|---|
| `TMDB_API_KEY` | – | v3 key or v4 read token |
| `MDBLIST_API_KEY` | – | optional |
| `DATA_DIR` | `./data` (`/data` in Docker) | SQLite + image cache |
| `PORT` | `8080` | |
| `USER1_NAME` / `USER2_NAME` | `Alexander` / `Malin` | the two fixed user slots; renaming keeps the account |
| `COOKIE_SECURE` | `false` | `true` behind HTTPS |

## Accounts

There is no admin. On the first visit, each person picks their name and sets a
password (Argon2id). Sessions are stored in SQLite behind an httpOnly,
SameSite=Lax cookie. Forgot your password? On the login page, *Sätt nytt
lösenord* lets you set a new one with no verification (by design, since the two
users trust each other). It also logs that person out everywhere else.

## Tests

```sh
go test ./...
```

The tests cover auth, the TMDB/MDBList clients and the cache (with an httptest
fake), reconciliation (overlaps, identical proposals, proposals already on the
board, slot draws, reopened slots, bubblare pool dedupe), the swap flow (X goes
back hidden to a new position with fresh tile ids, Y leaves the pool, the board
stays at 50), private ratings, and an HTTP-level no-leak test that sweeps every
endpoint and page through all phases.

## Layout

```
cmd/filmkvall/        server binary (also: -healthcheck)
cmd/devfake/          fake TMDB + MDBList for keyless development
internal/config/      AppName + env config
internal/db/          SQLite (modernc, no CGO) + embedded migrations
internal/auth/        user slots, Argon2id, sessions
internal/tmdb/        TMDB client (sv-SE with en-US fallback)
internal/mdblist/     MDBList ratings client
internal/movies/      metadata/ratings cache with refresh timestamps, poster proxy
internal/game/        lists, lock, reconciliation, board, swap, seen/ratings
internal/server/      HTTP routes, JSON API, templates
internal/fakeapi/     fake upstream used by tests and devfake
web/                  go:embed templates, CSS, vanilla JS, icons, font
```

## Credits

Movie data and images come from [TMDB](https://www.themoviedb.org/). This
product uses the TMDB API but is not endorsed or certified by TMDB. Streaming
availability comes from JustWatch via TMDB. Ratings come via
[MDBList](https://mdblist.com/). Display font: Big Shoulders (SIL Open Font
License, see `web/static/fonts/OFL.txt`).
