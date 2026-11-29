package server

import "net/http"

func (s *Server) boardRoutes(auth func(string, http.HandlerFunc)) {}
