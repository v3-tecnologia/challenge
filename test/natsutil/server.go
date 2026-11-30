package natsutil

import (
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
)

type Server struct {
	URL string
	srv *server.Server
}

func Start(t *testing.T) *Server {
	t.Helper()
	srv, err := server.NewServer(&server.Options{
		Host: "127.0.0.1", Port: -1, JetStream: true, StoreDir: t.TempDir(), NoLog: true, NoSigs: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	go srv.Start()
	if !srv.ReadyForConnections(10 * time.Second) {
		t.Fatal("embedded NATS did not start")
	}
	t.Cleanup(srv.Shutdown)
	return &Server{URL: srv.ClientURL(), srv: srv}
}

func (s *Server) Stop() { s.srv.Shutdown(); s.srv.WaitForShutdown() }

func Eventually(t *testing.T, within time.Duration, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(within); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out after %s waiting for: %s", within, what)
}
