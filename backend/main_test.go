package main

import (
	"net"
	"testing"
)

func TestListenOnAvailablePortSkipsOccupiedPort(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	startPort := occupied.Addr().(*net.TCPAddr).Port
	if startPort > 65535-portProbeRange {
		t.Skip("ephemeral port is too close to the upper limit")
	}

	listener, actualPort, err := listenOnAvailablePort(startPort)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if actualPort == startPort {
		t.Fatalf("selected occupied port %d", startPort)
	}
}
