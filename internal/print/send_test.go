package print

import (
	"bytes"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

func TestSendTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	got := make(chan []byte, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		data, _ := io.ReadAll(conn)
		got <- data
	}()

	if err := SendTCP(ln.Addr().String(), []byte("^XA^XZ")); err != nil {
		t.Fatalf("SendTCP: %v", err)
	}
	select {
	case data := <-got:
		if string(data) != "^XA^XZ" {
			t.Fatalf("got %q", data)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for job")
	}
}

func TestSendFileTransport(t *testing.T) {
	path := t.TempDir() + "/job.bin"
	payload := []byte("^XA^XZ")
	if err := Send("file:"+path, payload); err != nil {
		t.Fatalf("Send file: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("payload = %q", got)
	}
	if err := CheckAddress("file:" + path); err != nil {
		t.Fatalf("CheckAddress file: %v", err)
	}
}
