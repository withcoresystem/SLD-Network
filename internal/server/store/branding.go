package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Branding struct {
	DisplayName    string `json:"displayName"`
	LegalName      string `json:"legalName"`
	LogoAssetID    string `json:"logoAssetId,omitempty"`
	FaviconAssetID string `json:"faviconAssetId,omitempty"`
	PrimaryColor   string `json:"primaryColor"`
	AccentColor    string `json:"accentColor"`
	LoginMessage   string `json:"loginMessage"`
	SupportEmail   string `json:"supportEmail"`
	UpdatedBy      string `json:"updatedBy,omitempty"`
	UpdatedAt      string `json:"updatedAt,omitempty"`
}

type Asset struct {
	ID        string
	SHA256    string
	Kind      string
	MIME      string
	SizeBytes int64
	Path      string
	CreatedBy string
	CreatedAt string
}

func (s *Store) GetBranding(ctx context.Context) (Branding, error) {
	var b Branding
	var logo, favicon sql.NullString
	var updatedBy sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT display_name, legal_name, logo_asset_id, favicon_asset_id, primary_color,
		       accent_color, login_message, support_email, updated_by, updated_at
		FROM branding WHERE id = 1`).
		Scan(&b.DisplayName, &b.LegalName, &logo, &favicon, &b.PrimaryColor,
			&b.AccentColor, &b.LoginMessage, &b.SupportEmail, &updatedBy, &b.UpdatedAt)
	if err != nil {
		return Branding{}, err
	}
	b.LogoAssetID = logo.String
	b.FaviconAssetID = favicon.String
	b.UpdatedBy = updatedBy.String
	return b, nil
}

func (s *Store) UpdateBranding(ctx context.Context, b Branding, actorID, ip string) (Branding, error) {
	before, err := s.GetBranding(ctx)
	if err != nil {
		return Branding{}, err
	}
	b.DisplayName = strings.TrimSpace(b.DisplayName)
	if b.DisplayName == "" {
		return Branding{}, fmt.Errorf("display name is required")
	}
	b.PrimaryColor = normalizeColor(b.PrimaryColor, "#0f766e")
	b.AccentColor = normalizeColor(b.AccentColor, "#14b8a6")

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Branding{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		UPDATE branding SET display_name = ?, legal_name = ?, primary_color = ?, accent_color = ?,
			login_message = ?, support_email = ?, updated_by = NULLIF(?, ''), updated_at = ?
		WHERE id = 1`,
		b.DisplayName, strings.TrimSpace(b.LegalName), b.PrimaryColor, b.AccentColor,
		strings.TrimSpace(b.LoginMessage), strings.TrimSpace(b.SupportEmail), actorID, Now()); err != nil {
		return Branding{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID,
		Action: "branding.updated", ResourceType: "branding", ResourceID: "1",
		SourceIP: ip, Metadata: map[string]any{"before": before, "after": b},
	}); err != nil {
		return Branding{}, err
	}
	if err := tx.Commit(); err != nil {
		return Branding{}, err
	}
	return s.GetBranding(ctx)
}

func (s *Store) SetBrandingAsset(ctx context.Context, kind, assetID, actorID, ip string) (Branding, error) {
	column := ""
	switch kind {
	case "brand_logo":
		column = "logo_asset_id"
	case "brand_favicon":
		column = "favicon_asset_id"
	default:
		return Branding{}, fmt.Errorf("unsupported branding asset kind %q", kind)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Branding{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`UPDATE branding SET `+column+` = ?, updated_by = NULLIF(?, ''), updated_at = ? WHERE id = 1`,
		assetID, actorID, Now()); err != nil {
		return Branding{}, err
	}
	if err := s.WriteAudit(ctx, tx, AuditEvent{
		ActorType: actorType(actorID), ActorID: actorID,
		Action: "branding.asset_changed", ResourceType: "branding", ResourceID: "1",
		SourceIP: ip, Metadata: map[string]any{"kind": kind, "assetId": assetID},
	}); err != nil {
		return Branding{}, err
	}
	if err := tx.Commit(); err != nil {
		return Branding{}, err
	}
	return s.GetBranding(ctx)
}

func (s *Store) SaveAsset(ctx context.Context, kind, mime string, data []byte, actorID string) (Asset, error) {
	if len(data) == 0 {
		return Asset{}, fmt.Errorf("empty asset")
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	path := filepath.Join(s.dataDir, "assets", hash)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return Asset{}, err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, data, 0o600); err != nil {
			return Asset{}, err
		}
		if err := os.Rename(tmp, path); err != nil {
			_ = os.Remove(tmp)
			return Asset{}, err
		}
	}
	now := Now()
	id := NewID("ast")
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO assets(id, sha256, kind, mime, size_bytes, path, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?)
		ON CONFLICT(sha256) DO NOTHING`,
		id, hash, kind, mime, len(data), filepath.ToSlash(filepath.Join("assets", hash)), actorID, now); err != nil {
		return Asset{}, err
	}
	return s.GetAssetBySHA(ctx, hash)
}

func (s *Store) GetAsset(ctx context.Context, id string) (Asset, error) {
	return s.scanAsset(ctx, `SELECT id, sha256, kind, mime, size_bytes, path,
		COALESCE(created_by,''), created_at FROM assets WHERE id = ?`, id)
}

func (s *Store) GetAssetBySHA(ctx context.Context, sha string) (Asset, error) {
	return s.scanAsset(ctx, `SELECT id, sha256, kind, mime, size_bytes, path,
		COALESCE(created_by,''), created_at FROM assets WHERE sha256 = ?`, sha)
}

func (s *Store) scanAsset(ctx context.Context, query string, arg any) (Asset, error) {
	var a Asset
	err := s.db.QueryRowContext(ctx, query, arg).
		Scan(&a.ID, &a.SHA256, &a.Kind, &a.MIME, &a.SizeBytes, &a.Path, &a.CreatedBy, &a.CreatedAt)
	return a, err
}

func (s *Store) AssetFilePath(a Asset) string {
	return filepath.Join(s.dataDir, filepath.FromSlash(a.Path))
}

func normalizeColor(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	if len(value) == 7 && strings.HasPrefix(value, "#") {
		return strings.ToLower(value)
	}
	return fallback
}
