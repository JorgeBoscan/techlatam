package companiesadmin

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// ExportSchema is the schema every exported file must satisfy.
const ExportSchema = "admin_export.v1"

// File is the export (schemas/admin_export.v1.json): the pending changes, for the maintainer to commit to the data
// repo. Ids, names and flags only.
type File struct {
	Version           int           `json:"version"             yaml:"version"`
	GeneratedAt       string        `json:"generated_at"        yaml:"generated_at"`
	SettingsSetOrigin string        `json:"settings_set_origin" yaml:"settings_set_origin"`
	Companies         []FileCompany `json:"companies"           yaml:"companies"`
	Sources           []FileSource  `json:"sources"             yaml:"sources"`
}

// FileCompany is one pending company change; Name is set only for an add.
type FileCompany struct {
	Site    string `json:"site"           yaml:"site"`
	ID      string `json:"id"             yaml:"id"`
	Name    string `json:"name,omitempty" yaml:"name,omitempty"`
	Enabled bool   `json:"enabled"        yaml:"enabled"`
}

// FileSource is one pending source switch.
type FileSource struct {
	Site    string `json:"site"    yaml:"site"`
	Enabled bool   `json:"enabled" yaml:"enabled"`
}

// Export writes the audit row of this export, then returns the pending changes as a YAML file that validates against
// admin_export.v1. A failed audit refuses the export.
func (s *Service) Export(ctx context.Context, admin uuid.UUID) ([]byte, error) {
	q := store.New(s.cfg.Pool)

	if _, err := q.CreateAdminAuditEntry(
		ctx,
		auditEntry(admin, actionExport, targetCompanies, "", reasonExport),
	); err != nil {
		return nil, fmt.Errorf("companiesadmin: audit the export: %w", err)
	}

	base, err := s.cfg.Settings.ActiveSet(ctx)
	if err != nil {
		return nil, fmt.Errorf("companiesadmin: reading the active settings: %w", err)
	}

	return BuildExport(ctx, q, base, s.cfg.Schemas, s.cfg.Now())
}

// BuildExport reads the overrides that still differ from base, the active set without them, and returns them as YAML,
// validated against admin_export.v1 before it is returned. `admin export-data` calls it with a pool of its own.
func BuildExport(
	ctx context.Context, q *store.Queries, base *settings.Set, v *schema.Validator, now time.Time,
) ([]byte, error) {
	active, err := q.GetActiveSettingsSet(ctx)
	if err != nil {
		return nil, fmt.Errorf("companiesadmin: reading the active settings set: %w", err)
	}

	overlay, err := settings.LoadOverlay(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("companiesadmin: reading the pending changes: %w", err)
	}

	f := fileOf(overlay.Pending(base), base, active.Origin, now)

	raw, err := json.Marshal(f)
	if err != nil {
		return nil, fmt.Errorf("companiesadmin: encoding the export: %w", err)
	}

	var payload any
	if err = json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("companiesadmin: encoding the export: %w", err)
	}

	if err = v.Validate(ExportSchema, payload); err != nil {
		return nil, fmt.Errorf("companiesadmin: the export is not valid: %w", err)
	}

	out, err := yaml.Marshal(f)
	if err != nil {
		return nil, fmt.Errorf("companiesadmin: encoding the export: %w", err)
	}

	return out, nil
}

// fileOf is the export of the pending overrides. A name is written only for a company the data repo does not hold.
func fileOf(pending settings.Overlay, base *settings.Set, origin string, now time.Time) File {
	f := File{
		Version: 1, GeneratedAt: now.UTC().Format(time.RFC3339), SettingsSetOrigin: origin,
		Companies: []FileCompany{}, Sources: []FileSource{},
	}

	for _, c := range pending.Companies {
		e := FileCompany{Site: c.Site, ID: c.ID, Enabled: c.Enabled}
		if _, held := base.CompanyFor(c.Site, c.ID); !held {
			e.Name = c.Name
		}

		f.Companies = append(f.Companies, e)
	}

	for _, so := range pending.Sources {
		f.Sources = append(f.Sources, FileSource{Site: so.Site, Enabled: so.Enabled})
	}

	return f
}
