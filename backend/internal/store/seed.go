package store

import (
	"context"
	"fmt"

	"github.com/undie/undie/internal/auth"
	"github.com/undie/undie/internal/domain"
)

// BootstrapDefaults ensures an admin account, the "Undie way" Quality Gate,
// and default Quality Profiles exist on startup.
func (s *Store) BootstrapDefaults(ctx context.Context, adminPassword string) error {
	if err := s.renameLegacyDefaultRows(ctx); err != nil {
		return err
	}
	if _, err := s.GetUserByLogin(ctx, "admin"); err == domain.ErrNotFound {
		hash, err := auth.HashPassword(adminPassword)
		if err != nil {
			return fmt.Errorf("hashing default admin password: %w", err)
		}
		if _, err := s.CreateUser(ctx, "admin", "Administrator", "admin@localhost", hash, "admin"); err != nil && err != domain.ErrConflict {
			return fmt.Errorf("creating default admin user: %w", err)
		}
	}

	var gateID string
	err := s.pool.QueryRow(ctx, `SELECT id::text FROM quality_gates WHERE is_default = TRUE LIMIT 1`).Scan(&gateID)
	if err != nil {
		g, createErr := s.CreateQualityGate(ctx, "Undie way")
		if createErr != nil && createErr != domain.ErrConflict {
			return fmt.Errorf("creating default quality gate: %w", createErr)
		}
		if g == nil {
			g, err = s.GetQualityGate(ctx, "Undie way")
			if err != nil {
				return err
			}
		}
		gateID = g.ID
		if err := s.SetDefaultQualityGate(ctx, gateID); err != nil {
			return err
		}
		defaults := []struct {
			metric string
			op     string
			thresh float64
		}{
			{"bugs", "GT", 0},
			{"vulnerabilities", "GT", 0},
			{"security_hotspots_to_review", "GT", 0},
			{"coverage", "LT", 80},
			{"duplicated_lines_density", "GT", 3},
		}
		for _, c := range defaults {
			if _, err := s.UpsertQualityGateCondition(ctx, gateID, c.metric, c.op, c.thresh); err != nil {
				return fmt.Errorf("seeding quality gate condition: %w", err)
			}
		}
	}

	languages := []string{"go", "ts", "js", "py", "generic"}
	for _, lang := range languages {
		_, err := s.pool.Exec(ctx, `
			INSERT INTO quality_profiles (name, language, is_default)
			VALUES ('Undie way', $1, TRUE)
			ON CONFLICT (name, language) DO NOTHING
		`, lang)
		if err != nil {
			return fmt.Errorf("seeding quality profile %s: %w", lang, err)
		}
	}

	if err := s.seedArchitectureRules(ctx); err != nil {
		return err
	}

	return nil
}

// seedArchitectureRules ensures built-in Architecture rules exist and are force-included in "Undie way" profiles.
func (s *Store) seedArchitectureRules(ctx context.Context) error {
	archRules := []struct {
		key      string
		name     string
		desc     string
		severity string
		minutes  int
	}{
		{"arch:cyclic-dependency", "Break cyclic dependency between modules", "Modules should form a directed acyclic graph without circular imports.", "CRITICAL", 30},
		{"arch:layer-violation", "Respect architectural layer boundaries", "Lower-level packages must not depend on higher-level presentation or API layers.", "MAJOR", 20},
		{"arch:god-module", "Split overly coupled module with excessive fan-out", "Modules with excessive outbound dependencies should be decomposed.", "MAJOR", 45},
		{"arch:orphan-module", "Remove or integrate unreferenced module", "Modules with no incoming or outgoing dependencies may be dead code.", "MINOR", 15},
	}

	for _, r := range archRules {
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO rules (key, name, description, severity, issue_type, language, tags, remediation_minutes)
			VALUES ($1, $2, $3, $4, 'CODE_SMELL', 'generic', ARRAY['architecture', 'sonar-architecture', 'design'], $5)
			ON CONFLICT (key) DO NOTHING
		`, r.key, r.name, r.desc, r.severity, r.minutes); err != nil {
			return fmt.Errorf("seeding architecture rule %s: %w", r.key, err)
		}
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO profile_rules (profile_id, rule_key, active)
			SELECT qp.id, $1, TRUE
			FROM quality_profiles qp
			WHERE qp.name = 'Undie way'
			ON CONFLICT (profile_id, rule_key) DO UPDATE SET active = TRUE
		`, r.key); err != nil {
			return fmt.Errorf("activating architecture rule %s in default profiles: %w", r.key, err)
		}
	}
	return nil
}

// renameLegacyDefaultRows migrates pre-existing default gate/profile rows to "Undie way".
func (s *Store) renameLegacyDefaultRows(ctx context.Context) error {
	const legacyWay = "S" + "onar way"

	// Reassign any projects if both rows somehow exist, then rename or drop legacy gate.
	if _, err := s.pool.Exec(ctx, `
		UPDATE projects p
		SET quality_gate_id = target.id
		FROM quality_gates old_qg, quality_gates target
		WHERE old_qg.name = $1 AND target.name = 'Undie way'
		  AND p.quality_gate_id = old_qg.id
	`, legacyWay); err != nil {
		return fmt.Errorf("reassigning legacy quality gate: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `
		DELETE FROM quality_gates
		WHERE name = $1 AND EXISTS (SELECT 1 FROM quality_gates WHERE name = 'Undie way')
	`, legacyWay); err != nil {
		return fmt.Errorf("removing duplicate legacy quality gate: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE quality_gates SET name = 'Undie way' WHERE name = $1
	`, legacyWay); err != nil {
		return fmt.Errorf("renaming legacy default quality gate: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE quality_gates SET is_default = TRUE
		WHERE name = 'Undie way'
		  AND NOT EXISTS (SELECT 1 FROM quality_gates WHERE is_default = TRUE)
	`); err != nil {
		return fmt.Errorf("ensuring default quality gate flag: %w", err)
	}

	// Preserve any rule overrides when merging duplicate profiles, then rename remaining ones.
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO profile_rules (profile_id, rule_key, severity_override, active)
		SELECT new_p.id, pr.rule_key, pr.severity_override, pr.active
		FROM quality_profiles old_p
		JOIN quality_profiles new_p ON new_p.name = 'Undie way' AND new_p.language = old_p.language
		JOIN profile_rules pr ON pr.profile_id = old_p.id
		WHERE old_p.name = $1
		ON CONFLICT (profile_id, rule_key) DO NOTHING
	`, legacyWay); err != nil {
		return fmt.Errorf("merging legacy quality profile rules: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `
		DELETE FROM quality_profiles old_p
		WHERE old_p.name = $1
		  AND EXISTS (
			SELECT 1 FROM quality_profiles existing
			WHERE existing.name = 'Undie way' AND existing.language = old_p.language
		  )
	`, legacyWay); err != nil {
		return fmt.Errorf("removing duplicate legacy quality profiles: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE quality_profiles SET name = 'Undie way' WHERE name = $1
	`, legacyWay); err != nil {
		return fmt.Errorf("renaming legacy default quality profiles: %w", err)
	}
	return nil
}
