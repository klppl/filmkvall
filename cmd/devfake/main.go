// Command devfake serves a fake TMDB + MDBList API for local development
// without real API keys. Point the app at it with:
//
//	TMDB_API_KEY=dev TMDB_BASE_URL=http://localhost:8090/3 TMDB_IMAGE_URL=http://localhost:8090/t/p \
//	MDBLIST_API_KEY=dev MDBLIST_BASE_URL=http://localhost:8090/mdb go run ./cmd/filmkvall
package main

import (
	"flag"
	"log"
	"net/http"

	"filmkvall/internal/fakeapi"
)

func main() {
	addr := flag.String("addr", ":8090", "listen address")
	n := flag.Int("n", 150, "number of fake movies")
	flag.Parse()
	log.Printf("fake TMDB/MDBList on %s (%d movies)", *addr, *n)
	log.Fatal(http.ListenAndServe(*addr, fakeapi.New(*n).Handler()))
}
