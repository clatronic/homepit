package main

// HomePit Instrumente on a second PC looks for this one in the network again when its address has changed. Before it shows
// its key, it asks for a proof that it has found the right PC.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"regexp"
)

var proofQuestion = regexp.MustCompile(`^[0-9a-f]{32,64}$`)

// proofOf contains the address, so nobody can pass the question on to us and show our answer as their own.
// instrumente/link.go does the same.
func proofOf(key, question, ip string) string {
	m := hmac.New(sha256.New, []byte(key))
	io.WriteString(m, "homepit-proof|"+question+"|"+ip)
	return hex.EncodeToString(m.Sum(nil))
}

func (s *server) proof(w http.ResponseWriter, r *http.Request) {
	question := r.URL.Query().Get("n")
	own, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr) // where the question has really arrived
	if !ok || r.Method != http.MethodGet || !proofQuestion.MatchString(question) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	key, _ := s.secrets()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, "homepit-proof "+proofOf(key, question, own.IP.String()))
}
