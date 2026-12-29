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
	conn, err := net.DialTimeout("tcp4", *addr, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	Exchange(t, conn, "embedded", *sender)
}
