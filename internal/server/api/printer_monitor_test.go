package api

import "testing"

func TestPrinterCheckAddress(t *testing.T) {
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"192.168.1.50:9100", "192.168.1.50:9100", true},
		{"tcp://192.168.1.50:9100", "192.168.1.50:9100", true},
		{"192.168.1.50", "192.168.1.50:9100", true},
		{"usb:/dev/usb/lp0", "", false},
		{"spool:Printer", "", false},
		{"file:/tmp/job", "", false},
	}
	for _, tc := range cases {
		got, ok := printerCheckAddress(tc.raw)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("printerCheckAddress(%q) = %q,%v want %q,%v", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}
