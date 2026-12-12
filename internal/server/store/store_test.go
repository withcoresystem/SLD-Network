package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "sld-network.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SeedRBAC(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestMultiRolePermissions(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user, err := st.CreateUser(ctx, CreateUserInput{
		Username: "multi", DisplayName: "Multi Role", PasswordHash: "x",
		Roles: []string{"operator", "designer"}, PrimaryRole: "operator",
	}, "", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(user.Roles) != 2 || user.PrimaryRole != "operator" {
		t.Fatalf("unexpected roles: %+v primary=%q", user.Roles, user.PrimaryRole)
	}
	perms, err := st.PermissionsForRoles(ctx, user.Roles)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"print.submit", "template.write", "template.publish", "dataset.preview"} {
		if !perms[p] {
			t.Fatalf("missing permission %s", p)
		}
	}
	if perms["user.manage"] {
		t.Fatal("operator/designer unexpectedly has user.manage")
	}
}

func TestAuditChain(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	if _, err := st.CreateUser(ctx, CreateUserInput{
		Username: "audit", PasswordHash: "x", Roles: []string{"admin"}, PrimaryRole: "admin",
	}, "", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	rows, err := st.db.QueryContext(ctx,
		`SELECT event_seq, prev_hash, event_hash FROM audit_events ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var lastHash string
	var count int
	for rows.Next() {
		var seq int
		var prev, hash string
		if err := rows.Scan(&seq, &prev, &hash); err != nil {
			t.Fatal(err)
		}
		count++
		if seq != count {
			t.Fatalf("seq=%d want %d", seq, count)
		}
		if count > 1 && prev != lastHash {
			t.Fatalf("event %d prev hash mismatch", count)
		}
		if hash == "" || prev == hash {
			t.Fatalf("invalid hash at event %d", count)
		}
		lastHash = hash
	}
	if count == 0 {
		t.Fatal("no audit events")
	}
}

func TestSessionLifecycle(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user, err := st.CreateUser(ctx, CreateUserInput{
		Username: "session", PasswordHash: "x", Roles: []string{"admin"}, PrimaryRole: "admin",
	}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	tokenHash := HashToken("token")
	if err := st.CreateSession(ctx, user.ID, tokenHash, "csrf", "127.0.0.1", "test",
		time.Now().Add(time.Hour), time.Now().Add(8*time.Hour)); err != nil {
		t.Fatal(err)
	}
	sess, err := st.GetSession(ctx, tokenHash)
	if err != nil {
		t.Fatal(err)
	}
	if sess.UserID != user.ID || sess.CSRF != "csrf" {
		t.Fatalf("unexpected session: %+v", sess)
	}
	if err := st.DeleteSession(ctx, tokenHash, user.ID, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetSession(ctx, tokenHash); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected no rows, got %v", err)
	}
}

func TestBrandingAsset(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	asset, err := st.SaveAsset(ctx, "brand_logo", "image/png", []byte("png-data"), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(st.AssetFilePath(asset)); err != nil {
		t.Fatal(err)
	}
	b, err := st.SetBrandingAsset(ctx, "brand_logo", asset.ID, "", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if b.LogoAssetID != asset.ID {
		t.Fatalf("logo id = %q", b.LogoAssetID)
	}
	b2, err := st.UpdateBranding(ctx, Branding{
		DisplayName: "Acme", LegalName: "Acme Ltd", PrimaryColor: "#1d4ed8",
		AccentColor: "#0ea5e9", LoginMessage: "Welcome",
	}, "", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if b2.DisplayName != "Acme" || b2.LogoAssetID != asset.ID {
		t.Fatalf("unexpected branding: %+v", b2)
	}
}

func TestSessionIdleAndAbsoluteExpiry(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	user, err := st.CreateUser(ctx, CreateUserInput{
		Username: "session-limits", PasswordHash: "x", Roles: []string{"admin"}, PrimaryRole: "admin",
	}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	idleToken := HashToken("idle-expired")
	if err := st.CreateSession(ctx, user.ID, idleToken, "csrf", "", "", now.Add(-time.Minute), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetSession(ctx, idleToken); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("idle-expired session should be rejected, got %v", err)
	}
	absoluteToken := HashToken("absolute-expired")
	if err := st.CreateSession(ctx, user.ID, absoluteToken, "csrf", "", "", now.Add(time.Hour), now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetSession(ctx, absoluteToken); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("absolute-expired session should be rejected, got %v", err)
	}

	touchToken := HashToken("touch")
	absolute := now.Add(8 * time.Hour)
	if err := st.CreateSession(ctx, user.ID, touchToken, "csrf", "", "", now.Add(time.Minute), absolute); err != nil {
		t.Fatal(err)
	}
	if err := st.TouchSession(ctx, touchToken, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	sess, err := st.GetSession(ctx, touchToken)
	if err != nil {
		t.Fatal(err)
	}
	if delta := sess.ExpiresAt.Sub(now.Add(2 * time.Hour)); delta < -time.Second || delta > time.Second {
		t.Fatalf("idle expiry not extended: %v", sess.ExpiresAt)
	}
	if err := st.TouchSession(ctx, touchToken, now.Add(12*time.Hour)); err != nil {
		t.Fatal(err)
	}
	sess, err = st.GetSession(ctx, touchToken)
	if err != nil {
		t.Fatal(err)
	}
	if delta := sess.ExpiresAt.Sub(absolute); delta < -time.Second || delta > time.Second {
		t.Fatalf("absolute cap not enforced: %v want %v", sess.ExpiresAt, absolute)
	}
}
