package config

import "testing"

func TestDefaultAdminUsername(t *testing.T) {
	t.Setenv("SLD_NETWORK_ADMIN_USER", "")
	cfg := Load()
	if cfg.AdminUsername != "sldadmin" {
		t.Fatalf("default admin username = %q, want sldadmin", cfg.AdminUsername)
	}
}
