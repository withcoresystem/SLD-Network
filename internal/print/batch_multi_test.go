package print

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/withcoresystem/sld-network/internal/label"
)

func TestSendBatchMultiUp(t *testing.T) {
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
			_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			data, _ := io.ReadAll(conn)
			conn.Close()
			received <- len(data)
		}
	}()

	tpl := label.SampleTemplate()
	tpl.Size = label.Size{WidthMM: 50, HeightMM: 30}
	tpl.Layout = &label.Layout{
		Media: "custom", MediaWidthMM: 120, MediaHeightMM: 80,
		Margin:  label.Margin{Top: 5, Right: 5, Bottom: 5, Left: 5},
		Columns: 2, Rows: 2, GapXMM: 2, GapYMm: 2,
	}
	profile := Profile{ID: "t", Protocol: "zpl", Address: ln.Addr().String(), DPI: 203, Darkness: 15, Speed: 4}
	rows := []map[string]any{
		{"Customer": "A"}, {"Customer": "B"}, {"Customer": "C"}, {"Customer": "D"}, {"Customer": "E"},
	}
	res, err := SendBatchWithCancel(tpl, profile, 1, rows, nil)
	if err != nil {
		t.Fatalf("SendBatchWithCancel: %v", err)
	}
	if res.Jobs != 2 {
		t.Fatalf("jobs = %d, want 2 pages", res.Jobs)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-received:
		case <-time.After(4 * time.Second):
			t.Fatal("timeout waiting for page job")
		}
	}
}
