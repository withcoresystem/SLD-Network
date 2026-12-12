package print

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestSendBatch(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	received := make(chan int, 2)
	go func() {
		for i := 0; i < 2; i++ {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			data, _ := io.ReadAll(conn)
			conn.Close()
			received <- len(data)
		}
	}()

	profile := Profile{
		ID: "test", Protocol: "zpl", Mode: "native", Address: ln.Addr().String(),
		DPI: 203, Darkness: 15, Speed: 4,
	}
	rows := []map[string]any{
		{"customer": "Nguyễn Văn A"},
		{"customer": "Trần Thị B"},
	}
	res, err := SendBatchWithCancel(label.SampleTemplate(), profile, 1, rows, nil)
	if err != nil {
		t.Fatalf("SendBatchWithCancel: %v", err)
	}
	if res.Jobs != 2 || res.Bytes <= 0 {
		t.Fatalf("result = %#v", res)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-received:
		case <-time.After(3 * time.Second):
			t.Fatal("timeout waiting for job")
		}
	}
}

func TestSendBatchCancelBeforeFirstJob(t *testing.T) {
	profile := Profile{
		ID: "test", Protocol: "zpl", Mode: "raster",
		Address: "127.0.0.1:1", DPI: 203, Darkness: 15, Speed: 4,
	}
	rows := []map[string]any{{"customer": "A"}, {"customer": "B"}}
	res, err := SendBatchWithCancel(label.SampleTemplate(), profile, 1, rows, func() bool { return true })
	if err != nil {
		t.Fatalf("SendBatchWithCancel: %v", err)
	}
	if !res.Cancelled || res.Jobs != 0 {
		t.Fatalf("result = %#v, want cancelled before first job", res)
	}
}
