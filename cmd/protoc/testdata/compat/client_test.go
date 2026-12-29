package compat

import (
	"flag"
	"net"
	"testing"
	"time"
)

var addr = flag.String("addr", "", "upstream test listener")
var sender = flag.String("sender", "", "peer that sends the first frame")

func TestClient(t *testing.T) {
	if *addr == "" {
		testSelf(t)
		return
	}
	conn, err := net.DialTimeout("tcp4", *addr, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	Exchange(t, conn, backend, *sender)
}

// A static-only exchange checks both codecs without the standard runtime.
func testSelf(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.DialTimeout("tcp4", listener.Addr().String(), 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	server, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	for role, conn := range map[string]net.Conn{"server": server, "client": client} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			defer conn.Close()
			Exchange(t, conn, role, "server")
		})
	}
}
