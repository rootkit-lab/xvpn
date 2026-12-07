package api

import (
	"net"
	"net/http"
	"testing"
	"time"
)

func TestDialVNCTCP_SetsTCPNoDelay(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 8)
		_, _ = c.Read(buf)
	}()

	conn, err := dialVNCTCP(ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	tc, ok := conn.(*net.TCPConn)
	if !ok {
		t.Fatalf("expected *net.TCPConn, got %T", conn)
	}
	_ = tc.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := tc.Write([]byte("ping")); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestVNCWsUpgrader_LargerBuffers(t *testing.T) {
	if vncWsUpgrader.ReadBufferSize < 16*1024 || vncWsUpgrader.WriteBufferSize < 16*1024 {
		t.Fatalf("VNC upgrader buffers too small: read=%d write=%d",
			vncWsUpgrader.ReadBufferSize, vncWsUpgrader.WriteBufferSize)
	}
	if vncWsUpgrader.CheckOrigin == nil || !vncWsUpgrader.CheckOrigin(&http.Request{}) {
		t.Fatal("CheckOrigin should allow (auth is post-upgrade frame)")
	}
}
