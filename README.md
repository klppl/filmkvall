# Filmkväll

Private movie-night app for two people: collect secret watchlists, reconcile them,
then scratch a hidden poster board to pick tonight's film. The name lives in
`internal/config/config.go` (`AppName`).

Status: milestone 1 (scaffold + auth). Full setup docs, Dockerfile and
docker-compose arrive in milestone 6.

## Run locally

```sh
go run ./cmd/filmkvall          # http://localhost:8080
go test ./...
```

Env vars (see `.env.example`): `PORT` (8080), `DATA_DIR` (`./data`),
`USER1_NAME` (Alexander), `USER2_NAME` (Malin), `COOKIE_SECURE` (false),
`TMDB_API_KEY`, `MDBLIST_API_KEY`.

## Layout

```
cmd/filmkvall/        main: config, DB, HTTP server
internal/config/      AppName constant + env config
internal/db/          SQLite (modernc, no CGO) + embedded SQL migrations
internal/auth/        Argon2id passwords, user slots, SQLite sessions
internal/server/      routes, middleware, handlers
web/                  go:embed templates (Swedish UI) + static CSS/JS
```
