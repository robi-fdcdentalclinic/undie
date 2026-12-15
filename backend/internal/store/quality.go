package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/undie/undie/internal/domain"
)

// DeriveCleanCode maps legacy issueType + severity to Clean Code Attributes & Impacts.
func DeriveCleanCode(issueType, severity string) (string, []domain.QualityImpact) {
	impactSev := "MEDIUM"
	switch severity {
	case domain.SeverityBlocker, domain.SeverityCritical:
		impactSev = "HIGH"
	case domain.SeverityMinor, domain.SeverityInfo:
		impactSev = "LOW"
	}

	switch issueType {
	case domain.IssueTypeVulnerability:
		return "TRUSTWORTHY", []domain.QualityImpact{{SoftwareQuality: "SECURITY", Severity: impactSev}}
	case domain.IssueTypeSecurityHotspot:
		return "LAWFUL", []domain.QualityImpact{{SoftwareQuality: "SECURITY", Severity: impactSev}}
	case domain.IssueTypeBug:
		return "LOGICAL", []domain.QualityImpact{{SoftwareQuality: "RELIABILITY", Severity: impactSev}}
	default:
		return "CONVENTIONAL", []domain.QualityImpact{{SoftwareQuality: "MAINTAINABILITY", Severity: impactSev}}
	}
}

func (s *Store) ListQualityGates(ctx context.Context) ([]domain.QualityGate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, name, is_default, created_at, updated_at
		FROM quality_gates
		ORDER BY is_default DESC, name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing quality gates: %w", err)
	}
	defer rows.Close()

	gates := make([]domain.QualityGate, 0)
	gateIdx := make(map[string]int)
	for rows.Next() {
		var g domain.QualityGate
		if err := rows.Scan(&g.ID, &g.Name, &g.IsDefault, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning quality gate: %w", err)
		}
		g.Conditions = make([]domain.QualityGateCondition, 0)
		gateIdx[g.ID] = len(gates)
		gates = append(gates, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating quality gates: %w", err)
	}

	condRows, err := s.pool.Query(ctx, `
		SELECT id::text, gate_id::text, metric_key, operator, error_threshold
		FROM quality_gate_conditions
		ORDER BY metric_key ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing quality gate conditions: %w", err)
	}
	defer condRows.Close()

	for condRows.Next() {
		var c domain.QualityGateCondition
		if err := condRows.Scan(&c.ID, &c.GateID, &c.MetricKey, &c.Operator, &c.ErrorThreshold); err != nil {
			return nil, fmt.Errorf("scanning condition: %w", err)
		}
		if idx, ok := gateIdx[c.GateID]; ok {
			gates[idx].Conditions = append(gates[idx].Conditions, c)
		}
	}
	if err := condRows.Err(); err != nil {
		return nil, fmt.Errorf("iterating conditions: %w", err)
	}

	return gates, nil
}

func (s *Store) GetQualityGate(ctx context.Context, idOrName string) (*domain.QualityGate, error) {
	var g domain.QualityGate
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, name, is_default, created_at, updated_at
		FROM quality_gates
		WHERE id::text = $1 OR name = $1
	`, idOrName).Scan(&g.ID, &g.Name, &g.IsDefault, &g.CreatedAt, &g.UpdatedAt)
	if err != nil {
		return nil, mapErr(err)
	}

	g.Conditions = make([]domain.QualityGateCondition, 0)
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, gate_id::text, metric_key, operator, error_threshold
		FROM quality_gate_conditions
		WHERE gate_id = $1::uuid
		ORDER BY metric_key ASC
	`, g.ID)
	if err != nil {
		return nil, fmt.Errorf("getting gate conditions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var c domain.QualityGateCondition
		if err := rows.Scan(&c.ID, &c.GateID, &c.MetricKey, &c.Operator, &c.ErrorThreshold); err != nil {
			return nil, fmt.Errorf("scanning condition: %w", err)
		}
		g.Conditions = append(g.Conditions, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating conditions: %w", err)
	}
	return &g, nil
}

func (s *Store) GetDefaultQualityGate(ctx context.Context) (*domain.QualityGate, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		SELECT id::text FROM quality_gates WHERE is_default = TRUE LIMIT 1
	`).Scan(&id)
	if err != nil {
		return nil, mapErr(err)
	}
	return s.GetQualityGate(ctx, id)
}

func (s *Store) CreateQualityGate(ctx context.Context, name string) (*domain.QualityGate, error) {
	var g domain.QualityGate
	err := s.pool.QueryRow(ctx, `
		INSERT INTO quality_gates (name) VALUES ($1)
		RETURNING id::text, name, is_default, created_at, updated_at
	`, name).Scan(&g.ID, &g.Name, &g.IsDefault, &g.CreatedAt, &g.UpdatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	g.Conditions = make([]domain.QualityGateCondition, 0)
	return &g, nil
}

func (s *Store) SetDefaultQualityGate(ctx context.Context, gateID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `UPDATE quality_gates SET is_default = FALSE`); err != nil {
		return mapErr(err)
	}
	tag, err := tx.Exec(ctx, `UPDATE quality_gates SET is_default = TRUE, updated_at = NOW() WHERE id = $1::uuid`, gateID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return tx.Commit(ctx)
}

func (s *Store) UpsertQualityGateCondition(ctx context.Context, gateID, metricKey, operator string, threshold float64) (*domain.QualityGateCondition, error) {
	var c domain.QualityGateCondition
	err := s.pool.QueryRow(ctx, `
		INSERT INTO quality_gate_conditions (gate_id, metric_key, operator, error_threshold)
		VALUES ($1::uuid, $2, $3, $4)
		ON CONFLICT (gate_id, metric_key)
		DO UPDATE SET operator = EXCLUDED.operator, error_threshold = EXCLUDED.error_threshold
		RETURNING id::text, gate_id::text, metric_key, operator, error_threshold
	`, gateID, metricKey, operator, threshold).Scan(
		&c.ID, &c.GateID, &c.MetricKey, &c.Operator, &c.ErrorThreshold,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	return &c, nil
}

func (s *Store) DeleteQualityGateCondition(ctx context.Context, conditionID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM quality_gate_conditions WHERE id = $1::uuid`, conditionID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteQualityGate(ctx context.Context, gateID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM quality_gates WHERE id = $1::uuid AND is_default = FALSE`, gateID)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) UpsertRule(ctx context.Context, r domain.Rule) error {
	normalizeRuleDefaults(&r)
	impactsJSON, _ := json.Marshal(r.Impacts)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO rules (
			key, name, description, severity, issue_type, clean_code_attribute, impacts,
			why_issue, how_to_fix, noncompliant_example, compliant_example, cwe_ids, owasp_categories,
			language, tags, remediation_minutes
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (key) DO UPDATE SET
			name = COALESCE(NULLIF(EXCLUDED.name, ''), rules.name),
			description = COALESCE(NULLIF(EXCLUDED.description, ''), rules.description)
	`, r.Key, r.Name, r.Description, r.Severity, r.IssueType, r.CleanCodeAttribute, impactsJSON,
		r.WhyIssue, r.HowToFix, r.NoncompliantExample, r.CompliantExample, r.CWEIDs, r.OWASPCategories,
		r.Language, r.Tags, r.RemediationMinutes)
	return mapErr(err)
}

func (s *Store) CreateRule(ctx context.Context, r domain.Rule) (*domain.Rule, error) {
	normalizeRuleDefaults(&r)
	impactsJSON, _ := json.Marshal(r.Impacts)
	var out domain.Rule
	var rawImpacts []byte
	err := s.pool.QueryRow(ctx, `
		INSERT INTO rules (
			key, name, description, severity, issue_type, clean_code_attribute, impacts,
			why_issue, how_to_fix, noncompliant_example, compliant_example, cwe_ids, owasp_categories,
			language, tags, remediation_minutes
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		RETURNING key, name, description, severity, issue_type, clean_code_attribute, impacts,
		          why_issue, how_to_fix, noncompliant_example, compliant_example, cwe_ids, owasp_categories,
		          language, tags, remediation_minutes, created_at
	`, r.Key, r.Name, r.Description, r.Severity, r.IssueType, r.CleanCodeAttribute, impactsJSON,
		r.WhyIssue, r.HowToFix, r.NoncompliantExample, r.CompliantExample, r.CWEIDs, r.OWASPCategories,
		r.Language, r.Tags, r.RemediationMinutes).Scan(
		&out.Key, &out.Name, &out.Description, &out.Severity, &out.IssueType, &out.CleanCodeAttribute, &rawImpacts,
		&out.WhyIssue, &out.HowToFix, &out.NoncompliantExample, &out.CompliantExample, &out.CWEIDs, &out.OWASPCategories,
		&out.Language, &out.Tags, &out.RemediationMinutes, &out.CreatedAt,
	)
	if err != nil {
		return nil, mapErr(err)
	}
	_ = json.Unmarshal(rawImpacts, &out.Impacts)
	ensureRuleSlices(&out)
	return &out, nil
}

func (s *Store) SearchRules(ctx context.Context, query, language, issueType, severity string) ([]domain.Rule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT key, name, description, severity, issue_type, clean_code_attribute, impacts,
		       why_issue, how_to_fix, noncompliant_example, compliant_example, cwe_ids, owasp_categories,
		       language, tags, remediation_minutes, created_at
		FROM rules
		WHERE ($1 = '' OR key ILIKE '%' || $1 || '%' ESCAPE '\' OR name ILIKE '%' || $1 || '%' ESCAPE '\' OR description ILIKE '%' || $1 || '%' ESCAPE '\')
		  AND ($2 = '' OR language = $2)
		  AND ($3 = '' OR issue_type = $3)
		  AND ($4 = '' OR severity = $4)
		ORDER BY key ASC
		LIMIT 500
	`, escapeLike(query), language, issueType, severity)
	if err != nil {
		return nil, fmt.Errorf("searching rules: %w", err)
	}
	defer rows.Close()

	rules := make([]domain.Rule, 0)
	for rows.Next() {
		var r domain.Rule
		var rawImpacts []byte
		if err := rows.Scan(
			&r.Key, &r.Name, &r.Description, &r.Severity, &r.IssueType, &r.CleanCodeAttribute, &rawImpacts,
			&r.WhyIssue, &r.HowToFix, &r.NoncompliantExample, &r.CompliantExample, &r.CWEIDs, &r.OWASPCategories,
			&r.Language, &r.Tags, &r.RemediationMinutes, &r.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning rule: %w", err)
		}
		_ = json.Unmarshal(rawImpacts, &r.Impacts)
		ensureRuleSlices(&r)
		rules = append(rules, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating rules: %w", err)
	}
	return rules, nil
}

func normalizeRuleDefaults(r *domain.Rule) {
	if r.Tags == nil {
		r.Tags = []string{}
	}
	if r.CWEIDs == nil {
		r.CWEIDs = []string{}
	}
	if r.OWASPCategories == nil {
		r.OWASPCategories = []string{}
	}
	if r.RemediationMinutes <= 0 {
		r.RemediationMinutes = 10
	}
	if r.Language == "" {
		r.Language = "generic"
	}
	attr, imps := DeriveCleanCode(r.IssueType, r.Severity)
	if r.CleanCodeAttribute == "" {
		r.CleanCodeAttribute = attr
	}
	if len(r.Impacts) == 0 {
		r.Impacts = imps
	}
}

func ensureRuleSlices(r *domain.Rule) {
	if r.Tags == nil {
		r.Tags = []string{}
	}
	if r.CWEIDs == nil {
		r.CWEIDs = []string{}
	}
	if r.OWASPCategories == nil {
		r.OWASPCategories = []string{}
	}
	if len(r.Impacts) == 0 {
		_, r.Impacts = DeriveCleanCode(r.IssueType, r.Severity)
	}
}

func (s *Store) ListQualityProfiles(ctx context.Context, language string) ([]domain.QualityProfile, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.id::text, p.name, p.language, p.parent_id::text, COALESCE(parent.name, ''), p.is_default,
		       COUNT(pr.rule_key) FILTER (WHERE pr.active = TRUE) AS active_rules,
		       p.created_at, p.updated_at
		FROM quality_profiles p
		LEFT JOIN quality_profiles parent ON parent.id = p.parent_id
		LEFT JOIN profile_rules pr ON pr.profile_id = p.id
		WHERE ($1 = '' OR p.language = $1)
		GROUP BY p.id, parent.name
		ORDER BY p.language ASC, p.is_default DESC, p.name ASC
	`, language)
	if err != nil {
		return nil, fmt.Errorf("listing quality profiles: %w", err)
	}
	defer rows.Close()

	profiles := make([]domain.QualityProfile, 0)
	for rows.Next() {
		var p domain.QualityProfile
		if err := rows.Scan(&p.ID, &p.Name, &p.Language, &p.ParentID, &p.ParentName, &p.IsDefault, &p.ActiveRules, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning quality profile: %w", err)
		}
		profiles = append(profiles, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating quality profiles: %w", err)
	}
	return profiles, nil
}

func (s *Store) CreateQualityProfile(ctx context.Context, name, language string, parentID *string) (*domain.QualityProfile, error) {
	if parentID != nil && *parentID != "" {
		var pLang string
		if err := s.pool.QueryRow(ctx, `SELECT language FROM quality_profiles WHERE id = $1::uuid`, *parentID).Scan(&pLang); err != nil {
			return nil, mapErr(err)
		}
		if pLang != language {
			return nil, fmt.Errorf("%w: parent profile language (%s) must match (%s)", domain.ErrInvalidInput, pLang, language)
		}
	} else {
		parentID = nil
	}
	var p domain.QualityProfile
	err := s.pool.QueryRow(ctx, `
		INSERT INTO quality_profiles (name, language, parent_id)
		VALUES ($1, $2, $3::uuid)
		RETURNING id::text, name, language, parent_id::text, is_default, 0, created_at, updated_at
	`, name, language, parentID).Scan(&p.ID, &p.Name, &p.Language, &p.ParentID, &p.IsDefault, &p.ActiveRules, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	return &p, nil
}

func (s *Store) SetDefaultQualityProfile(ctx context.Context, profileID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var language string
	if err := tx.QueryRow(ctx, `SELECT language FROM quality_profiles WHERE id = $1::uuid`, profileID).Scan(&language); err != nil {
		return mapErr(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE quality_profiles SET is_default = FALSE WHERE language = $1`, language); err != nil {
		return mapErr(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE quality_profiles SET is_default = TRUE, updated_at = NOW() WHERE id = $1::uuid`, profileID); err != nil {
		return mapErr(err)
	}
	return tx.Commit(ctx)
}

func (s *Store) SetProfileRule(ctx context.Context, profileID, ruleKey string, active bool, severityOverride *string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO profile_rules (profile_id, rule_key, severity_override, active)
		VALUES ($1::uuid, $2, $3, $4)
		ON CONFLICT (profile_id, rule_key) DO UPDATE SET
			active = EXCLUDED.active,
			severity_override = EXCLUDED.severity_override
	`, profileID, ruleKey, severityOverride, active)
	return mapErr(err)
}

func (s *Store) ListProfileRules(ctx context.Context, profileID string) ([]domain.ProfileRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT pr.profile_id::text, pr.rule_key, pr.severity_override, pr.active,
		       r.name, r.description, r.severity, r.issue_type, r.language, r.tags, r.remediation_minutes, r.created_at
		FROM profile_rules pr
		JOIN rules r ON r.key = pr.rule_key
		WHERE pr.profile_id = $1::uuid
		ORDER BY pr.rule_key ASC
	`, profileID)
	if err != nil {
		return nil, fmt.Errorf("listing profile rules: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ProfileRule, 0)
	for rows.Next() {
		var pr domain.ProfileRule
		var r domain.Rule
		if err := rows.Scan(
			&pr.ProfileID, &pr.RuleKey, &pr.SeverityOverride, &pr.Active,
			&r.Name, &r.Description, &r.Severity, &r.IssueType, &r.Language, &r.Tags, &r.RemediationMinutes, &r.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning profile rule: %w", err)
		}
		r.Key = pr.RuleKey
		if r.Tags == nil {
			r.Tags = []string{}
		}
		pr.Rule = &r
		out = append(out, pr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating profile rules: %w", err)
	}
	return out, nil
}

// GetDefaultProfileRuleMap returns active/severity overrides for default profiles keyed by rule_key.
func (s *Store) GetDefaultProfileRuleMap(ctx context.Context) (map[string]domain.ProfileRule, error) {
	return s.GetEffectiveProfileRuleMapForProject(ctx, "")
}

// GetEffectiveProfileRuleMapForProject resolves rule overrides per language using
// project-assigned profiles (falling back to language defaults) and parent profile inheritance.
func (s *Store) GetEffectiveProfileRuleMapForProject(ctx context.Context, projectID string) (map[string]domain.ProfileRule, error) {
	type profileNode struct {
		id       string
		language string
		parentID string
	}
	chosen := make(map[string]profileNode)

	// Load defaults first, then override per language if the project has explicit profile assignments.
	defRows, err := s.pool.Query(ctx, `
		SELECT id::text, language, COALESCE(parent_id::text, '')
		FROM quality_profiles
		WHERE is_default = TRUE
	`)
	if err != nil {
		return nil, fmt.Errorf("loading default profiles: %w", err)
	}
	for defRows.Next() {
		var n profileNode
		if err := defRows.Scan(&n.id, &n.language, &n.parentID); err != nil {
			defRows.Close()
			return nil, fmt.Errorf("scanning default profile: %w", err)
		}
		chosen[n.language] = n
	}
	defRows.Close()

	if projectID != "" {
		pRows, err := s.pool.Query(ctx, `
			SELECT p.id::text, p.language, COALESCE(p.parent_id::text, '')
			FROM project_quality_profiles pqp
			JOIN quality_profiles p ON p.id = pqp.profile_id
			WHERE pqp.project_id = $1::uuid
		`, projectID)
		if err != nil {
			return nil, fmt.Errorf("loading project profile assignments: %w", err)
		}
		for pRows.Next() {
			var n profileNode
			if err := pRows.Scan(&n.id, &n.language, &n.parentID); err != nil {
				pRows.Close()
				return nil, fmt.Errorf("scanning project profile: %w", err)
			}
			chosen[n.language] = n
		}
		pRows.Close()
	}

	parentMap := make(map[string]string)
	allPRows, err := s.pool.Query(ctx, `SELECT id::text, COALESCE(parent_id::text, '') FROM quality_profiles`)
	if err == nil {
		for allPRows.Next() {
			var id, pid string
			if allPRows.Scan(&id, &pid) == nil {
				parentMap[id] = pid
			}
		}
		allPRows.Close()
	}

	var chains [][]string
	needSet := make(map[string]struct{})
	for _, n := range chosen {
		var chain []string
		seen := make(map[string]bool)
		cur := n.id
		for cur != "" && !seen[cur] {
			seen[cur] = true
			chain = append(chain, cur)
			needSet[cur] = struct{}{}
			cur = parentMap[cur]
		}
		chains = append(chains, chain)
	}

	res := make(map[string]domain.ProfileRule)
	if len(needSet) == 0 {
		return res, nil
	}

	needIDs := make([]string, 0, len(needSet))
	for id := range needSet {
		needIDs = append(needIDs, id)
	}
	rRows, err := s.pool.Query(ctx, `
		SELECT profile_id::text, rule_key, severity_override, active
		FROM profile_rules
		WHERE profile_id = ANY($1::uuid[])
	`, needIDs)
	if err != nil {
		return nil, fmt.Errorf("loading rules for profiles: %w", err)
	}
	defer rRows.Close()

	byProfile := make(map[string][]domain.ProfileRule, len(needIDs))
	for rRows.Next() {
		var pr domain.ProfileRule
		if err := rRows.Scan(&pr.ProfileID, &pr.RuleKey, &pr.SeverityOverride, &pr.Active); err != nil {
			return nil, fmt.Errorf("scanning profile rule: %w", err)
		}
		byProfile[pr.ProfileID] = append(byProfile[pr.ProfileID], pr)
	}
	if err := rRows.Err(); err != nil {
		return nil, fmt.Errorf("iterating profile rules: %w", err)
	}

	// Apply ancestors first so child overrides take precedence.
	for _, chain := range chains {
		for i := len(chain) - 1; i >= 0; i-- {
			for _, pr := range byProfile[chain[i]] {
				res[pr.RuleKey] = pr
			}
		}
	}
	return res, nil
}

func (s *Store) ExportQualityProfile(ctx context.Context, profileID string) (*domain.QualityProfileExport, error) {
	var exp domain.QualityProfileExport
	err := s.pool.QueryRow(ctx, `
		SELECT p.name, p.language, COALESCE(parent.name, '')
		FROM quality_profiles p
		LEFT JOIN quality_profiles parent ON parent.id = p.parent_id
		WHERE p.id = $1::uuid
	`, profileID).Scan(&exp.Name, &exp.Language, &exp.ParentName)
	if err != nil {
		return nil, mapErr(err)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT rule_key, active, severity_override
		FROM profile_rules
		WHERE profile_id = $1::uuid
		ORDER BY rule_key ASC
	`, profileID)
	if err != nil {
		return nil, fmt.Errorf("exporting profile rules: %w", err)
	}
	defer rows.Close()
	exp.Rules = make([]domain.QualityProfileExportRule, 0)
	for rows.Next() {
		var item domain.QualityProfileExportRule
		if err := rows.Scan(&item.RuleKey, &item.Active, &item.SeverityOverride); err != nil {
			return nil, fmt.Errorf("scanning exported rule: %w", err)
		}
		exp.Rules = append(exp.Rules, item)
	}
	return &exp, rows.Err()
}

func (s *Store) ImportQualityProfile(ctx context.Context, exp domain.QualityProfileExport) (*domain.QualityProfile, error) {
	var parentID *string
	if exp.ParentName != "" {
		var pid string
		if err := s.pool.QueryRow(ctx, `SELECT id::text FROM quality_profiles WHERE name = $1 AND language = $2`, exp.ParentName, exp.Language).Scan(&pid); err == nil {
			parentID = &pid
		}
	}
	var p domain.QualityProfile
	err := s.pool.QueryRow(ctx, `
		INSERT INTO quality_profiles (name, language, parent_id)
		VALUES ($1, $2, $3::uuid)
		ON CONFLICT (name, language) DO UPDATE SET
			parent_id = COALESCE(EXCLUDED.parent_id, quality_profiles.parent_id),
			updated_at = NOW()
		RETURNING id::text, name, language, parent_id::text, is_default, 0, created_at, updated_at
	`, exp.Name, exp.Language, parentID).Scan(&p.ID, &p.Name, &p.Language, &p.ParentID, &p.IsDefault, &p.ActiveRules, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	for _, r := range exp.Rules {
		// Ensure placeholder rule exists when importing into a fresh server.
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO rules (key, name, severity, issue_type, language)
			VALUES ($1, $1, 'MAJOR', 'CODE_SMELL', $2)
			ON CONFLICT (key) DO NOTHING
		`, r.RuleKey, exp.Language)
		if err := s.SetProfileRule(ctx, p.ID, r.RuleKey, r.Active, r.SeverityOverride); err != nil {
			return nil, err
		}
		if r.Active {
			p.ActiveRules++
		}
	}
	return &p, nil
}

func (s *Store) AssignProjectQualityProfile(ctx context.Context, projectKey, language, profileID string) error {
	proj, err := s.GetProjectByKey(ctx, projectKey)
	if err != nil {
		return err
	}
	if profileID == "" {
		_, err := s.pool.Exec(ctx, `DELETE FROM project_quality_profiles WHERE project_id = $1::uuid AND language = $2`, proj.ID, language)
		return mapErr(err)
	}
	var pLang string
	if err := s.pool.QueryRow(ctx, `SELECT language FROM quality_profiles WHERE id = $1::uuid`, profileID).Scan(&pLang); err != nil {
		return mapErr(err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO project_quality_profiles (project_id, language, profile_id)
		VALUES ($1::uuid, $2, $3::uuid)
		ON CONFLICT (project_id, language) DO UPDATE SET profile_id = EXCLUDED.profile_id
	`, proj.ID, pLang, profileID)
	return mapErr(err)
}

func (s *Store) ListProjectQualityProfiles(ctx context.Context, projectKey string) ([]domain.ProjectQualityProfileAssignment, error) {
	proj, err := s.GetProjectByKey(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT pqp.project_id::text, pqp.language, pqp.profile_id::text, qp.name
		FROM project_quality_profiles pqp
		JOIN quality_profiles qp ON qp.id = pqp.profile_id
		WHERE pqp.project_id = $1::uuid
		ORDER BY pqp.language ASC
	`, proj.ID)
	if err != nil {
		return nil, fmt.Errorf("listing project profiles: %w", err)
	}
	defer rows.Close()
	out := make([]domain.ProjectQualityProfileAssignment, 0)
	for rows.Next() {
		var item domain.ProjectQualityProfileAssignment
		if err := rows.Scan(&item.ProjectID, &item.Language, &item.ProfileID, &item.ProfileName); err != nil {
			return nil, fmt.Errorf("scanning project profile: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
