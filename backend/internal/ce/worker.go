package ce

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gowok/plugins/cache"
	"github.com/gowok/plugins/opentelemetry/tracer"
	"github.com/jackc/pgx/v5"
	"github.com/undie/undie/internal/domain"
	"github.com/undie/undie/internal/report"
	"github.com/undie/undie/internal/store"
	"go.opentelemetry.io/otel/attribute"
)

// Engine runs background Compute Engine workers that process submitted analysis reports.
type Engine struct {
	store      *store.Store
	workers    int
	httpClient *http.Client
	notifyCh   chan struct{}
	broker     *Broker
	wg         sync.WaitGroup
}

func NewEngine(s *store.Store, workers int) *Engine {
	if workers <= 0 {
		workers = 2
	}
	return &Engine{
		store:   s,
		workers: workers,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        64,
				MaxIdleConnsPerHost: 16,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		notifyCh: make(chan struct{}, 64),
		broker:   NewBroker(),
	}
}

func (e *Engine) Subscribe() chan TaskEvent {
	return e.broker.Subscribe()
}

func (e *Engine) Unsubscribe(ch chan TaskEvent) {
	e.broker.Unsubscribe(ch)
}

// Wake hints workers that a new CE task was enqueued.
func (e *Engine) Wake() {
	select {
	case e.notifyCh <- struct{}{}:
	default:
	}
}

func (e *Engine) Start(ctx context.Context) {
	if recovered, err := e.store.RecoverStaleCETasks(ctx, 10*time.Minute); err != nil {
		slog.Warn("failed recovering stale ce tasks", "error", err)
	} else if recovered > 0 {
		slog.Info("recovered stale ce tasks", "count", recovered)
	}

	for i := 0; i < e.workers; i++ {
		workerID := i + 1
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			e.runWorker(ctx, workerID)
		}()
	}
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.runHousekeeping(ctx)
	}()
	slog.Info("compute engine started", "workers", e.workers)
}

func (e *Engine) runHousekeeping(ctx context.Context) {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if recovered, err := e.store.RecoverStaleCETasks(ctx, 10*time.Minute); err == nil && recovered > 0 {
				slog.Info("recovered stale ce tasks", "count", recovered)
				e.Wake()
			}
			res, err := e.store.RunHousekeeping(ctx, 30, 30)
			if err != nil && !errors.Is(err, context.Canceled) {
				slog.Warn("housekeeping failed", "error", err)
				continue
			}
			if res.PrunedBranches > 0 || res.ExpiredTokens > 0 || res.PrunedDeliveries > 0 {
				slog.Info("housekeeping completed",
					"prunedBranches", res.PrunedBranches,
					"expiredTokens", res.ExpiredTokens,
					"prunedDeliveries", res.PrunedDeliveries,
				)
			}
		}
	}
}

func (e *Engine) Wait() {
	e.wg.Wait()
	slog.Info("compute engine stopped")
}

func (e *Engine) runWorker(ctx context.Context, workerID int) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil {
			return
		}

		processed, err := e.processOne(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("compute engine worker error", "worker", workerID, "error", err)
		}
		if processed {
			continue
		}

		select {
		case <-ctx.Done():
			return
		case <-e.notifyCh:
		case <-ticker.C:
		}
	}
}

func (e *Engine) processOne(ctx context.Context) (bool, error) {
	task, err := e.store.ClaimNextCETask(ctx)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return false, nil
		}
		return false, err
	}

	var pHeader struct {
		ProjectKey string `json:"projectKey"`
	}
	_ = json.Unmarshal(task.Payload, &pHeader)
	e.broker.Publish(TaskEvent{
		TaskID:     task.ID,
		ProjectKey: pHeader.ProjectKey,
		BranchName: task.BranchName,
		Status:     domain.TaskStatusInProgress,
	})

	if err := e.executeTask(ctx, task); err != nil {
		slog.Error("ce task failed", "taskId", task.ID, "error", err)
		_ = e.store.MarkCETaskFailed(ctx, task.ID, err.Error())
		e.broker.Publish(TaskEvent{
			TaskID:       task.ID,
			ProjectKey:   pHeader.ProjectKey,
			BranchName:   task.BranchName,
			Status:       domain.TaskStatusFailed,
			ErrorMessage: err.Error(),
		})
		return true, nil
	}
	return true, nil
}

func (e *Engine) executeTask(ctx context.Context, task *domain.CETask) error {
	ctx, span := tracer.Start(ctx, "ce.execute_task")
	defer span.End()

	var payload domain.ReportPayload
	if err := json.Unmarshal(task.Payload, &payload); err != nil {
		span.RecordError(err)
		return fmt.Errorf("invalid report payload: %w", err)
	}
	if strings.TrimSpace(payload.ProjectKey) == "" {
		return fmt.Errorf("report missing projectKey")
	}
	span.SetAttributes(
		attribute.String("project.key", payload.ProjectKey),
		attribute.String("branch.name", task.BranchName),
	)

	project, branch, err := e.store.EnsureProjectAndBranch(ctx, payload.ProjectKey, payload.ProjectName, payload.Branch)
	if err != nil {
		return fmt.Errorf("ensuring project and branch: %w", err)
	}
	hadPriorAnalysis := branch.LastAnalysisID != nil && *branch.LastAnalysisID != ""

	var gate *domain.QualityGate
	if project.QualityGateID != nil && *project.QualityGateID != "" {
		gate, err = e.store.GetQualityGate(ctx, *project.QualityGateID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return fmt.Errorf("loading project quality gate: %w", err)
		}
	}
	if gate == nil {
		gate, err = e.store.GetDefaultQualityGate(ctx)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return fmt.Errorf("loading default quality gate: %w", err)
		}
	}

	profileRules, err := e.store.GetEffectiveProfileRuleMapForProject(ctx, project.ID)
	if err != nil {
		return fmt.Errorf("loading profile rules: %w", err)
	}

	// Compute rolling-window duplications when files were uploaded without duplication metadata.
	needsDup := false
	for _, f := range payload.Files {
		if f.Content != "" && len(f.DuplicatedLines) == 0 && f.DuplicatedDensity == 0 {
			needsDup = true
			break
		}
	}
	if needsDup {
		report.ComputeDuplications(payload.Files)
	}

	tx, err := e.store.Pool().Begin(ctx)
	if err != nil {
		return fmt.Errorf("beginning ce tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	attrJSON := []byte("{}")
	if payload.Attribution != nil {
		if b, err := json.Marshal(payload.Attribution); err == nil {
			attrJSON = b
		}
	}

	var analysisID string
	err = tx.QueryRow(ctx, `
		INSERT INTO analyses (project_id, branch_id, revision, status, scan_attribution)
		VALUES ($1::uuid, $2::uuid, $3, 'SUCCESS', $4::jsonb)
		RETURNING id::text
	`, project.ID, branch.ID, payload.Revision, string(attrJSON)).Scan(&analysisID)
	if err != nil {
		return fmt.Errorf("inserting analysis: %w", err)
	}

	fileComponentIDs := make(map[string]string, len(payload.Files))
	fileLineAuthors := make(map[string]map[int]string, len(payload.Files))
	fileMetrics := make(map[string]map[string]float64, len(payload.Files))
	seenDirs := make(map[string]struct{})
	totalLOC := 0
	totalComplexity := 0
	covSum := 0.0
	covWeight := 0.0
	dupSum := 0.0
	dupWeight := 0.0

	for _, f := range payload.Files {
		cleanPath := filepath.ToSlash(filepath.Clean(strings.TrimPrefix(f.Path, "./")))
		if cleanPath == "" || cleanPath == "." {
			continue
		}
		lang := f.Language
		if lang == "" {
			lang = report.DetectLanguage(cleanPath)
		}
		linesCount := f.Lines
		if linesCount <= 0 && f.Content != "" {
			linesCount = countLines(f.Content)
		}
		totalLOC += linesCount
		complexity := f.Complexity
		if complexity <= 0 && f.Content != "" {
			complexity = report.ComputeComplexity(f.Content, lang)
		}
		totalComplexity += complexity

		if dir := filepath.ToSlash(filepath.Dir(cleanPath)); dir != "." && dir != "" {
			if _, ok := seenDirs[dir]; !ok {
				seenDirs[dir] = struct{}{}
				dirKey := project.Key + ":" + dir
				_, _ = tx.Exec(ctx, `
					INSERT INTO components (project_id, branch_id, key, path, name, qualifier, language, lines_count)
					VALUES ($1::uuid, $2::uuid, $3, $4, $5, 'DIR', '', 0)
					ON CONFLICT (branch_id, key) DO UPDATE SET updated_at = NOW()
				`, project.ID, branch.ID, dirKey, dir, filepath.Base(dir))
			}
		}

		covLines := nonNilInts(f.CoveredLines)
		uncovLines := nonNilInts(f.UncoveredLines)
		dupLines := nonNilInts(f.DuplicatedLines)
		dupBlocksJSON, _ := json.Marshal(f.DuplicatedBlocks)
		if len(f.DuplicatedBlocks) == 0 {
			dupBlocksJSON = []byte("[]")
		}
		contentHash := strings.TrimSpace(f.ContentHash)
		if contentHash == "" && f.Content != "" {
			sum := sha256.Sum256([]byte(f.Content))
			contentHash = hex.EncodeToString(sum[:])
		}

		compKey := project.Key + ":" + cleanPath
		var compID string
		err := tx.QueryRow(ctx, `
			INSERT INTO components (
				project_id, branch_id, key, path, name, qualifier, language, source_text, source_sha256, lines_count,
				covered_lines, uncovered_lines, duplicated_lines, duplicated_blocks, updated_at
			)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, 'FIL', $6, $7, $8, $9, $10, $11, $12, $13, NOW())
			ON CONFLICT (branch_id, key) DO UPDATE SET
				language = EXCLUDED.language,
				source_text = CASE WHEN EXCLUDED.source_text <> '' THEN EXCLUDED.source_text ELSE components.source_text END,
				source_sha256 = CASE WHEN EXCLUDED.source_sha256 <> '' THEN EXCLUDED.source_sha256 ELSE components.source_sha256 END,
				lines_count = CASE WHEN EXCLUDED.lines_count > 0 THEN EXCLUDED.lines_count ELSE components.lines_count END,
				covered_lines = EXCLUDED.covered_lines,
				uncovered_lines = EXCLUDED.uncovered_lines,
				duplicated_lines = EXCLUDED.duplicated_lines,
				duplicated_blocks = EXCLUDED.duplicated_blocks,
				updated_at = NOW()
			RETURNING id::text
		`, project.ID, branch.ID, compKey, cleanPath, filepath.Base(cleanPath), lang, f.Content, contentHash, linesCount,
			covLines, uncovLines, dupLines, dupBlocksJSON).Scan(&compID)
		if err != nil {
			return fmt.Errorf("upserting component %s: %w", cleanPath, err)
		}
		fileComponentIDs[cleanPath] = compID
		if len(f.LineAuthors) > 0 {
			fileLineAuthors[cleanPath] = f.LineAuthors
		}
		fileMetrics[compID] = map[string]float64{
			"ncloc":      float64(linesCount),
			"complexity": float64(complexity),
		}
		if f.HasCoverage || len(covLines) > 0 || len(uncovLines) > 0 {
			pct := f.Coverage
			if !f.HasCoverage && (len(covLines)+len(uncovLines)) > 0 {
				pct = float64(len(covLines)) * 100.0 / float64(len(covLines)+len(uncovLines))
			}
			w := math.Max(float64(len(covLines)+len(uncovLines)), math.Max(float64(linesCount), 1))
			covSum += pct * w
			covWeight += w
			fileMetrics[compID]["coverage"] = math.Round(pct*10) / 10
		}
		if f.DuplicatedDensity > 0 || len(dupLines) > 0 {
			dd := f.DuplicatedDensity
			if dd == 0 && linesCount > 0 {
				dd = float64(len(dupLines)) * 100.0 / float64(linesCount)
			}
			w := math.Max(float64(linesCount), 1)
			dupSum += dd * w
			dupWeight += w
			fileMetrics[compID]["duplicated_lines_density"] = math.Round(dd*10) / 10
		}
	}

	// Ensure referenced issue files exist as component entries even when source files weren't uploaded.
	for _, iss := range payload.Issues {
		cleanPath := filepath.ToSlash(filepath.Clean(strings.TrimPrefix(iss.FilePath, "./")))
		if cleanPath == "" || cleanPath == "." {
			continue
		}
		if _, exists := fileComponentIDs[cleanPath]; exists {
			continue
		}
		lang := iss.Language
		if lang == "" {
			lang = report.DetectLanguage(cleanPath)
		}
		compKey := project.Key + ":" + cleanPath
		var compID string
		err := tx.QueryRow(ctx, `
			INSERT INTO components (project_id, branch_id, key, path, name, qualifier, language, lines_count, updated_at)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, 'FIL', $6, 0, NOW())
			ON CONFLICT (branch_id, key) DO UPDATE SET updated_at = NOW()
			RETURNING id::text
		`, project.ID, branch.ID, compKey, cleanPath, filepath.Base(cleanPath), lang).Scan(&compID)
		if err != nil {
			return fmt.Errorf("upserting issue component %s: %w", cleanPath, err)
		}
		fileComponentIDs[cleanPath] = compID
		fileMetrics[compID] = map[string]float64{}
	}

	// Preload users map for auto-assignment when issue author matches login or email.
	userByLoginOrEmail := make(map[string]string)
	if uRows, err := tx.Query(ctx, `SELECT id::text, lower(login), lower(email) FROM users WHERE active = TRUE`); err == nil {
		for uRows.Next() {
			var uid, login, email string
			if uRows.Scan(&uid, &login, &email) == nil {
				if login != "" {
					userByLoginOrEmail[login] = uid
				}
				if email != "" {
					userByLoginOrEmail[email] = uid
				}
			}
		}
		uRows.Close()
	}

	for _, rawIssue := range payload.Issues {
		cleanPath := filepath.ToSlash(filepath.Clean(strings.TrimPrefix(rawIssue.FilePath, "./")))
		if cleanPath == "." {
			cleanPath = ""
		}

		sev := strings.ToUpper(strings.TrimSpace(rawIssue.Severity))
		if !domain.ValidSeverities[sev] {
			sev = domain.SeverityMajor
		}
		iType := strings.ToUpper(strings.TrimSpace(rawIssue.Type))
		if !domain.ValidIssueTypes[iType] {
			iType = domain.IssueTypeCodeSmell
		}
		lang := rawIssue.Language
		if lang == "" {
			lang = report.DetectLanguage(cleanPath)
		}
		effort := rawIssue.EffortMinutes
		if effort <= 0 {
			effort = 10
		}
		ruleName := rawIssue.RuleName
		if ruleName == "" {
			ruleName = rawIssue.RuleKey
		}

		cleanAttr, impacts := store.DeriveCleanCode(iType, sev)
		impactsJSON, _ := json.Marshal(impacts)
		cweIDs, owaspCats := extractSecurityRefs(rawIssue.Tags)
		tags := rawIssue.Tags
		if tags == nil {
			tags = []string{}
		}

		_, err := tx.Exec(ctx, `
			INSERT INTO rules (
				key, name, description, severity, issue_type, clean_code_attribute, impacts,
				cwe_ids, owasp_categories, language, tags, remediation_minutes
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (key) DO NOTHING
		`, rawIssue.RuleKey, ruleName, rawIssue.RuleDesc, sev, iType, cleanAttr, impactsJSON,
			cweIDs, owaspCats, lang, tags, effort)
		if err != nil {
			return fmt.Errorf("upserting rule %s: %w", rawIssue.RuleKey, err)
		}

		if pr, ok := profileRules[rawIssue.RuleKey]; ok {
			if !pr.Active {
				continue
			}
			if pr.SeverityOverride != nil && domain.ValidSeverities[*pr.SeverityOverride] {
				sev = *pr.SeverityOverride
				cleanAttr, impacts = store.DeriveCleanCode(iType, sev)
				impactsJSON, _ = json.Marshal(impacts)
			}
		}

		fp := strings.TrimSpace(rawIssue.Fingerprint)
		if fp == "" {
			fp = report.ComputeFingerprint(rawIssue.RuleKey, cleanPath, rawIssue.Line, rawIssue.Message)
		}

		var compID *string
		if id, ok := fileComponentIDs[cleanPath]; ok {
			compID = &id
		}
		author := strings.TrimSpace(rawIssue.Author)
		if author == "" {
			if lm := fileLineAuthors[cleanPath]; lm != nil {
				if a := lm[rawIssue.Line]; a != "" {
					author = a
				}
			}
		}
		var autoAssigneeID *string
		if author != "" {
			if uid, ok := userByLoginOrEmail[strings.ToLower(author)]; ok {
				autoAssigneeID = &uid
			}
		}
		hotspotStatus := ""
		if iType == domain.IssueTypeSecurityHotspot {
			hotspotStatus = domain.HotspotToReview
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO issues (
				project_id, branch_id, component_id, file_path, rule_key, issue_type, severity,
				clean_code_attribute, impacts,
				status, resolution, hotspot_status, message, line, start_col, end_col,
				effort_minutes, assignee_id, author, fingerprint, first_analysis_id, last_analysis_id
			)
			VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7,
				$8, $9,
				'OPEN', '', $10, $11, $12, $13, $14,
				$15, $16::uuid, $17, $18, $19::uuid, $19::uuid
			)
			ON CONFLICT (branch_id, fingerprint) DO UPDATE SET
				component_id = EXCLUDED.component_id,
				file_path = EXCLUDED.file_path,
				message = EXCLUDED.message,
				line = EXCLUDED.line,
				start_col = EXCLUDED.start_col,
				end_col = EXCLUDED.end_col,
				author = CASE WHEN issues.author = '' THEN EXCLUDED.author ELSE issues.author END,
				assignee_id = COALESCE(issues.assignee_id, EXCLUDED.assignee_id),
				last_analysis_id = EXCLUDED.last_analysis_id,
				status = CASE WHEN issues.status = 'CLOSED' THEN 'REOPENED' ELSE issues.status END,
				resolution = CASE WHEN issues.status = 'CLOSED' THEN '' ELSE issues.resolution END,
				updated_at = NOW()
		`, project.ID, branch.ID, compID, cleanPath, rawIssue.RuleKey, iType, sev,
			cleanAttr, impactsJSON,
			hotspotStatus, rawIssue.Message, rawIssue.Line, rawIssue.StartCol, rawIssue.EndCol,
			effort, autoAssigneeID, author, fp, analysisID)
		if err != nil {
			return fmt.Errorf("upserting issue %s: %w", fp, err)
		}
	}

	// Auto-close issues from prior analyses that are no longer reported.
	_, err = tx.Exec(ctx, `
		UPDATE issues
		SET status = 'CLOSED', resolution = 'FIXED', updated_at = NOW()
		WHERE branch_id = $1::uuid
		  AND (last_analysis_id IS NULL OR last_analysis_id <> $2::uuid)
		  AND status IN ('OPEN', 'CONFIRMED', 'REOPENED', 'DEFERRED')
	`, branch.ID, analysisID)
	if err != nil {
		return fmt.Errorf("closing fixed issues: %w", err)
	}

	refBranchName := ""
	if payload.PRTargetBranch != "" {
		refBranchName = payload.PRTargetBranch
	} else if project.NewCodePeriodType == "REFERENCE_BRANCH" {
		refBranchName = project.NewCodePeriodValue
		if refBranchName == "" {
			refBranchName = project.DefaultBranch
		}
	}

	refFingerprints := make(map[string]bool)
	if refBranchName != "" && refBranchName != branch.Name {
		refRows, err := tx.Query(ctx, `
			SELECT i.fingerprint
			FROM issues i
			JOIN project_branches b ON b.id = i.branch_id
			WHERE b.project_id = $1::uuid AND b.name = $2
			  AND i.status IN ('OPEN', 'CONFIRMED', 'REOPENED')
		`, project.ID, refBranchName)
		if err == nil {
			for refRows.Next() {
				var fp string
				if refRows.Scan(&fp) == nil {
					refFingerprints[fp] = true
				}
			}
			refRows.Close()
		}
	}

	var daysCutoff time.Time
	useDaysCutoff := project.NewCodePeriodType == "NUMBER_OF_DAYS"
	if useDaysCutoff {
		days, convErr := strconv.Atoi(strings.TrimSpace(project.NewCodePeriodValue))
		if convErr != nil || days <= 0 {
			days = 30
		}
		daysCutoff = time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	}

	type issueSummary struct {
		bugs, vulns, smells, hotspots, hotspotsToReview       int
		newBugs, newVulns, newSmells, newHotspotsToReview     int
		debtMinutes                                           int
		maxBugSev, maxVulnSev                                 string
	}
	var sum issueSummary

	rows, err := tx.Query(ctx, `
		SELECT component_id::text, issue_type, severity, status, hotspot_status, effort_minutes, fingerprint, first_analysis_id::text, created_at
		FROM issues
		WHERE branch_id = $1::uuid
		  AND status IN ('OPEN', 'CONFIRMED', 'REOPENED')
	`, branch.ID)
	if err != nil {
		return fmt.Errorf("aggregating branch issues: %w", err)
	}
	for rows.Next() {
		var compID, firstAID *string
		var iType, sev, status, hStatus, fp string
		var effort int
		var createdAt time.Time
		if err := rows.Scan(&compID, &iType, &sev, &status, &hStatus, &effort, &fp, &firstAID, &createdAt); err != nil {
			rows.Close()
			return fmt.Errorf("scanning aggregated issue: %w", err)
		}

		isNew := false
		switch {
		case refBranchName != "" && refBranchName != branch.Name:
			isNew = !refFingerprints[fp]
		case useDaysCutoff:
			isNew = !createdAt.Before(daysCutoff)
		case hadPriorAnalysis:
			isNew = firstAID != nil && *firstAID == analysisID
		default:
			isNew = payload.PRNumber != ""
		}

		sum.debtMinutes += effort
		switch iType {
		case domain.IssueTypeBug:
			sum.bugs++
			if isNew {
				sum.newBugs++
			}
			sum.maxBugSev = maxSeverity(sum.maxBugSev, sev)
			if compID != nil && fileMetrics[*compID] != nil {
				fileMetrics[*compID]["bugs"]++
			}
		case domain.IssueTypeVulnerability:
			sum.vulns++
			if isNew {
				sum.newVulns++
			}
			sum.maxVulnSev = maxSeverity(sum.maxVulnSev, sev)
			if compID != nil && fileMetrics[*compID] != nil {
				fileMetrics[*compID]["vulnerabilities"]++
			}
		case domain.IssueTypeCodeSmell:
			sum.smells++
			if isNew {
				sum.newSmells++
			}
			if compID != nil && fileMetrics[*compID] != nil {
				fileMetrics[*compID]["code_smells"]++
			}
		case domain.IssueTypeSecurityHotspot:
			sum.hotspots++
			if hStatus == domain.HotspotToReview {
				sum.hotspotsToReview++
				if isNew {
					sum.newHotspotsToReview++
				}
			}
			if compID != nil && fileMetrics[*compID] != nil {
				fileMetrics[*compID]["security_hotspots"]++
			}
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterating aggregated issues: %w", err)
	}
	rows.Close()

	coverage := payload.Metrics["coverage"]
	if covWeight > 0 {
		coverage = math.Round((covSum/covWeight)*10) / 10
	}
	dupDensity := payload.Metrics["duplicated_lines_density"]
	if dupWeight > 0 {
		dupDensity = math.Round((dupSum/dupWeight)*10) / 10
	}
	if nclocOverride, ok := payload.Metrics["ncloc"]; ok && totalLOC == 0 {
		totalLOC = int(nclocOverride)
	}

	projectMetrics := map[string]float64{
		"ncloc":                           float64(totalLOC),
		"files":                           float64(len(fileComponentIDs)),
		"complexity":                      float64(totalComplexity),
		"bugs":                            float64(sum.bugs),
		"vulnerabilities":               float64(sum.vulns),
		"code_smells":                   float64(sum.smells),
		"security_hotspots":             float64(sum.hotspots),
		"security_hotspots_to_review":   float64(sum.hotspotsToReview),
		"new_bugs":                      float64(sum.newBugs),
		"new_vulnerabilities":           float64(sum.newVulns),
		"new_code_smells":               float64(sum.newSmells),
		"new_security_hotspots_to_review": float64(sum.newHotspotsToReview),
		"sqale_index":                   float64(sum.debtMinutes),
		"coverage":                      coverage,
		"new_coverage":                  coverage,
		"duplicated_lines_density":      dupDensity,
		"new_duplicated_lines_density":  dupDensity,
		"reliability_rating":            ratingFromSeverity(sum.maxBugSev),
		"security_rating":               ratingFromSeverity(sum.maxVulnSev),
		"sqale_rating":                  maintainabilityRating(sum.debtMinutes, totalLOC),
	}

	qgStatus, qgDetails := EvaluateQualityGate(gate, projectMetrics)
	switch qgStatus {
	case domain.QGStatusOK:
		projectMetrics["alert_status"] = 1
	case domain.QGStatusError:
		projectMetrics["alert_status"] = 0
	}

	measureCap := len(projectMetrics)
	for _, m := range fileMetrics {
		measureCap += len(m)
	}
	batch := make([]measureRow, 0, measureCap)
	for metricKey, val := range projectMetrics {
		batch = append(batch, measureRow{metricKey: metricKey, val: val})
	}
	for compID, metrics := range fileMetrics {
		cid := compID
		for metricKey, val := range metrics {
			batch = append(batch, measureRow{componentID: &cid, metricKey: metricKey, val: val})
		}
	}
	if err := insertMeasuresBatch(ctx, tx, project.ID, branch.ID, analysisID, batch); err != nil {
		return err
	}

	detailsJSON, err := json.Marshal(qgDetails)
	if err != nil {
		return fmt.Errorf("marshaling quality gate details: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE analyses SET quality_gate_status = $2, quality_gate_details = $3
		WHERE id = $1::uuid
	`, analysisID, qgStatus, detailsJSON); err != nil {
		return fmt.Errorf("updating analysis status: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE project_branches
		SET last_analysis_id = $2::uuid,
		    quality_gate_status = $3,
		    pr_number = CASE WHEN $4 <> '' THEN $4 ELSE pr_number END,
		    pr_target_branch = CASE WHEN $5 <> '' THEN $5 ELSE pr_target_branch END,
		    updated_at = NOW()
		WHERE id = $1::uuid
	`, branch.ID, analysisID, qgStatus, payload.PRNumber, payload.PRTargetBranch); err != nil {
		return fmt.Errorf("updating branch status: %w", err)
	}

	if err := persistParityArtifacts(ctx, tx, project.ID, branch.ID, branch.Name, analysisID, payload); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing ce tx: %w", err)
	}

	if err := e.store.MarkCETaskSuccess(ctx, task.ID, analysisID); err != nil {
		return fmt.Errorf("marking ce task success: %w", err)
	}
	if c, ok := cache.Cache[any]().Get(); ok {
		_ = c.Delete(ctx, "rules:all")
	}

	e.broker.Publish(TaskEvent{
		TaskID:            task.ID,
		ProjectKey:        project.Key,
		BranchName:        branch.Name,
		Status:            domain.TaskStatusSuccess,
		QualityGateStatus: qgStatus,
	})

	if qgStatus == domain.QGStatusError {
		e.store.NotifyProjectAdmins(
			context.Background(),
			project.ID,
			"quality_gate.failed",
			fmt.Sprintf("Quality Gate failed on %s (%s)", project.Name, branch.Name),
			fmt.Sprintf("Bugs: %.0f · Vulnerabilities: %.0f · Coverage: %.1f%%", projectMetrics["bugs"], projectMetrics["vulnerabilities"], projectMetrics["coverage"]),
			"/project/"+project.Key,
		)
	}

	go e.dispatchWebhooks(context.Background(), project, branch.Name, analysisID, qgStatus, qgDetails, projectMetrics)
	if payload.PRNumber != "" || payload.Revision != "" {
		go e.dispatchPRDecoration(context.Background(), project, branch.Name, payload.PRNumber, payload.Revision, qgStatus, qgDetails, projectMetrics, payload.Issues)
	}
	return nil
}

type measureRow struct {
	componentID *string
	metricKey   string
	val         float64
}

func insertMeasuresBatch(ctx context.Context, tx pgx.Tx, projectID, branchID, analysisID string, rows []measureRow) error {
	if len(rows) == 0 {
		return nil
	}
	compIDs := make([]*string, len(rows))
	metricKeys := make([]string, len(rows))
	values := make([]float64, len(rows))
	for i, r := range rows {
		compIDs[i] = r.componentID
		metricKeys[i] = r.metricKey
		values[i] = r.val
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO measures (project_id, branch_id, analysis_id, component_id, metric_key, value_num)
		SELECT $1::uuid, $2::uuid, $3::uuid, c_id, m_key, m_val
		FROM unnest($4::uuid[], $5::text[], $6::double precision[]) AS t(c_id, m_key, m_val)
	`, projectID, branchID, analysisID, compIDs, metricKeys, values); err != nil {
		return fmt.Errorf("inserting %d measures: %w", len(rows), err)
	}
	return nil
}

// EvaluateQualityGate scores metrics against each Quality Gate condition.
func EvaluateQualityGate(gate *domain.QualityGate, metrics map[string]float64) (string, []domain.QualityGateConditionResult) {
	if gate == nil || len(gate.Conditions) == 0 {
		return domain.QGStatusOK, []domain.QualityGateConditionResult{}
	}

	overall := domain.QGStatusOK
	results := make([]domain.QualityGateConditionResult, 0, len(gate.Conditions))
	for _, c := range gate.Conditions {
		actual := metrics[c.MetricKey]
		condStatus := domain.QGStatusOK
		switch c.Operator {
		case "GT":
			if actual > c.ErrorThreshold {
				condStatus = domain.QGStatusError
			}
		case "LT":
			if actual < c.ErrorThreshold {
				condStatus = domain.QGStatusError
			}
		}
		if condStatus == domain.QGStatusError {
			overall = domain.QGStatusError
		}
		results = append(results, domain.QualityGateConditionResult{
			MetricKey:      c.MetricKey,
			Operator:       c.Operator,
			ErrorThreshold: c.ErrorThreshold,
			ActualValue:    actual,
			Status:         condStatus,
		})
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].MetricKey < results[j].MetricKey
	})
	return overall, results
}

func (e *Engine) dispatchPRDecoration(ctx context.Context, project *domain.Project, branchName, prNumber, revision, qgStatus string, qgDetails []domain.QualityGateConditionResult, metrics map[string]float64, issues []domain.ReportIssue) {
	integrations, err := e.store.ListActiveSCMForProject(ctx, project.ID)
	if err != nil || len(integrations) == 0 {
		return
	}
	md := FormatPRComment(project, branchName, qgStatus, qgDetails, metrics)
	for _, scm := range integrations {
		if prNumber != "" {
			if err := PostPRDecoration(ctx, e.httpClient, scm, prNumber, md); err != nil {
				slog.Warn("pr decoration failed", "project", project.Key, "provider", scm.Provider, "pr", prNumber, "error", err)
			}
		}
		if scm.Provider == "github" && revision != "" {
			if err := PostGitHubCheckRun(ctx, e.httpClient, scm, revision, qgStatus, md, issues); err != nil {
				slog.Warn("github check-run failed", "project", project.Key, "revision", revision, "error", err)
			}
		}
	}
}

func (e *Engine) dispatchWebhooks(ctx context.Context, project *domain.Project, branchName, analysisID, qgStatus string, qgDetails []domain.QualityGateConditionResult, metrics map[string]float64) {
	hooks, err := e.store.ListActiveWebhooksForProject(ctx, project.ID)
	if err != nil || len(hooks) == 0 {
		return
	}

	bodyMap := map[string]any{
		"serverUrl":   "http://localhost:9000",
		"taskId":      analysisID,
		"status":      "SUCCESS",
		"analysedAt":  time.Now().UTC().Format(time.RFC3339),
		"project":     map[string]string{"key": project.Key, "name": project.Name},
		"branch":      map[string]string{"name": branchName},
		"qualityGate": map[string]any{"status": qgStatus, "conditions": qgDetails},
		"metrics":     metrics,
	}
	rawPayload, err := json.Marshal(bodyMap)
	if err != nil {
		return
	}

	for _, wh := range hooks {
		reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, wh.URL, bytes.NewReader(rawPayload))
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Undie-Project", project.Key)
		if wh.Secret != "" {
			mac := hmac.New(sha256.New, []byte(wh.Secret))
			mac.Write(rawPayload)
			req.Header.Set("X-Undie-Webhook-HMAC-SHA256", hex.EncodeToString(mac.Sum(nil)))
		}

		resp, err := e.httpClient.Do(req)
		statusCode := 0
		respText := ""
		success := false
		if err != nil {
			respText = err.Error()
		} else {
			statusCode = resp.StatusCode
			limited, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			respText = string(limited)
			success = statusCode >= 200 && statusCode < 300
		}
		cancel()
		_ = e.store.RecordWebhookDelivery(ctx, wh.ID, project.ID, analysisID, statusCode, rawPayload, respText, success)
	}
}

func extractSecurityRefs(tags []string) ([]string, []string) {
	cwes := []string{}
	owasps := []string{}
	for _, t := range tags {
		up := strings.ToUpper(strings.TrimSpace(t))
		if strings.HasPrefix(up, "CWE-") {
			cwes = append(cwes, up)
		} else if strings.Contains(up, "OWASP") || strings.HasPrefix(up, "A0") || strings.HasPrefix(up, "A1") {
			owasps = append(owasps, up)
		}
	}
	return cwes, owasps
}

func nonNilInts(in []int) []int {
	if in == nil {
		return []int{}
	}
	return in
}

func countLines(src string) int {
	if src == "" {
		return 0
	}
	count := 0
	for _, line := range strings.Split(src, "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

func severityRank(s string) int {
	switch s {
	case domain.SeverityBlocker:
		return 5
	case domain.SeverityCritical:
		return 4
	case domain.SeverityMajor:
		return 3
	case domain.SeverityMinor:
		return 2
	case domain.SeverityInfo:
		return 1
	default:
		return 0
	}
}

func maxSeverity(a, b string) string {
	if severityRank(b) > severityRank(a) {
		return b
	}
	return a
}

// ratingFromSeverity maps Undie's 1.0 (A) .. 5.0 (E) reliability/security rating scale.
func ratingFromSeverity(maxSev string) float64 {
	switch maxSev {
	case domain.SeverityBlocker:
		return 5
	case domain.SeverityCritical:
		return 4
	case domain.SeverityMajor:
		return 3
	case domain.SeverityMinor:
		return 2
	default:
		return 1
	}
}

// maintainabilityRating computes SQALE A-E rating based on technical debt ratio.
func maintainabilityRating(debtMinutes, ncloc int) float64 {
	if debtMinutes <= 0 {
		return 1
	}
	devCostMinutes := math.Max(float64(ncloc)*30.0, 30.0)
	ratio := float64(debtMinutes) / devCostMinutes
	switch {
	case ratio <= 0.05:
		return 1
	case ratio <= 0.10:
		return 2
	case ratio <= 0.20:
		return 3
	case ratio <= 0.50:
		return 4
	default:
		return 5
	}
}


func persistParityArtifacts(ctx context.Context, tx pgx.Tx, projectID, branchID, branchName, analysisID string, payload domain.ReportPayload) error {
	// 1. Reconcile issue_count_latest for the branch.
	if _, err := tx.Exec(ctx, `
		INSERT INTO issue_count_latest (branch_id, project_id, open_count, confirmed_count, reopened_count, deferred_count, resolved_count, closed_count, updated_at)
		SELECT
			$1::uuid,
			$2::uuid,
			COUNT(*) FILTER (WHERE status = 'OPEN'),
			COUNT(*) FILTER (WHERE status = 'CONFIRMED'),
			COUNT(*) FILTER (WHERE status = 'REOPENED'),
			COUNT(*) FILTER (WHERE status = 'DEFERRED'),
			COUNT(*) FILTER (WHERE status = 'RESOLVED'),
			COUNT(*) FILTER (WHERE status = 'CLOSED'),
			NOW()
		FROM issues
		WHERE branch_id = $1::uuid
		ON CONFLICT (branch_id) DO UPDATE SET
			open_count = EXCLUDED.open_count,
			confirmed_count = EXCLUDED.confirmed_count,
			reopened_count = EXCLUDED.reopened_count,
			deferred_count = EXCLUDED.deferred_count,
			resolved_count = EXCLUDED.resolved_count,
			closed_count = EXCLUDED.closed_count,
			updated_at = NOW()
	`, branchID, projectID); err != nil {
		return fmt.Errorf("upserting issue_count_latest: %w", err)
	}

	// 2. Roll up portfolio_issue_history from default/main branch history for all containing portfolios.
	if _, err := tx.Exec(ctx, `
		INSERT INTO portfolio_issue_history (portfolio_id, recorded_at, open_count, resolved_count, deferred_count, blocker_count, critical_count)
		SELECT
			pp.portfolio_id,
			NOW(),
			COALESCE(SUM(CASE WHEN i.status IN ('OPEN', 'CONFIRMED', 'REOPENED') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN i.status IN ('RESOLVED', 'CLOSED') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN i.status = 'DEFERRED' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN i.status IN ('OPEN', 'CONFIRMED', 'REOPENED') AND i.severity = 'BLOCKER' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN i.status IN ('OPEN', 'CONFIRMED', 'REOPENED') AND i.severity = 'CRITICAL' THEN 1 ELSE 0 END), 0)
		FROM portfolio_projects pp
		JOIN portfolio_projects member ON member.portfolio_id = pp.portfolio_id
		JOIN projects pr ON pr.id = member.project_id
		JOIN project_branches pb ON pb.project_id = pr.id AND pb.name = pr.default_branch
		LEFT JOIN issues i ON i.branch_id = pb.id
		WHERE pp.project_id = $1::uuid
		GROUP BY pp.portfolio_id
	`, projectID); err != nil {
		return fmt.Errorf("rolling up portfolio_issue_history: %w", err)
	}

	// 3. Persist CycloneDX SBOM/CBOM + SCA alerts + SCA TTR history if BOM is present.
	if len(payload.BOM) > 0 {
		parsed, err := report.ParseCycloneDX(payload.BOM)
		if err != nil {
			return fmt.Errorf("parsing CycloneDX BOM: %w", err)
		}
		algoJSON, _ := json.Marshal(parsed.AlgorithmsSummary)
		if _, err := tx.Exec(ctx, `
			INSERT INTO cbom_reports (project_id, branch_id, analysis_id, bom_format, spec_version, serial_number, component_count, crypto_asset_count, algorithms_summary, report_json)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9::jsonb, $10::jsonb)
		`, projectID, branchID, analysisID, parsed.BOMFormat, parsed.SpecVersion, parsed.SerialNumber, parsed.ComponentCount, parsed.CryptoAssetCount, string(algoJSON), string(payload.BOM)); err != nil {
			return fmt.Errorf("inserting cbom_report: %w", err)
		}

		for _, a := range parsed.Alerts {
			if _, err := tx.Exec(ctx, `
				INSERT INTO sca_alerts (project_id, branch_id, analysis_id, package_name, package_version, purl, cve_id, cwe_ids, casa_category, severity, status, pr_number, pr_branch, pr_target, description)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, 'OPEN', $11, $12, $13, $14)
				ON CONFLICT (branch_id, package_name, package_version, cve_id) DO UPDATE SET
					analysis_id = EXCLUDED.analysis_id,
					cwe_ids = EXCLUDED.cwe_ids,
					casa_category = EXCLUDED.casa_category,
					severity = EXCLUDED.severity,
					pr_number = CASE WHEN EXCLUDED.pr_number <> '' THEN EXCLUDED.pr_number ELSE sca_alerts.pr_number END,
					pr_branch = CASE WHEN EXCLUDED.pr_branch <> '' THEN EXCLUDED.pr_branch ELSE sca_alerts.pr_branch END,
					pr_target = CASE WHEN EXCLUDED.pr_target <> '' THEN EXCLUDED.pr_target ELSE sca_alerts.pr_target END,
					description = EXCLUDED.description,
					updated_at = NOW()
			`, projectID, branchID, analysisID, a.PackageName, a.PackageVersion, a.PURL, a.CVEID, a.CWEIDs, a.CASACategory, a.Severity, payload.PRNumber, branchName, payload.PRTargetBranch, a.Description); err != nil {
				return fmt.Errorf("upserting sca_alert: %w", err)
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO sca_ttr_history (project_id, branch_id, recorded_at, window_days, avg_ttr_hours, recent_resolved_count, recent_avg_ttr_hours)
			SELECT
				$1::uuid,
				$2::uuid,
				NOW(),
				30,
				COALESCE(AVG(EXTRACT(EPOCH FROM (resolved_at - created_at)) / 3600.0) FILTER (WHERE resolved_at IS NOT NULL), 0),
				COUNT(*) FILTER (WHERE resolved_at >= NOW() - INTERVAL '30 days'),
				COALESCE(AVG(EXTRACT(EPOCH FROM (resolved_at - created_at)) / 3600.0) FILTER (WHERE resolved_at >= NOW() - INTERVAL '30 days'), 0)
			FROM sca_alerts
			WHERE branch_id = $2::uuid
		`, projectID, branchID); err != nil {
			return fmt.Errorf("inserting sca_ttr_history: %w", err)
		}
	}

	// 4. Persist Architecture Organization Model if provided.
	if payload.Architecture != nil {
		archJSON, _ := json.Marshal(payload.Architecture)
		ver := payload.Architecture.ModelVersion
		if ver == "" {
			ver = "1.0"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO arch_org_models (project_id, branch_id, analysis_id, model_version, module_count, dependency_count, cycle_count, model_json)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8::jsonb)
		`, projectID, branchID, analysisID, ver, len(payload.Architecture.Modules), len(payload.Architecture.Dependencies), len(payload.Architecture.Cycles), string(archJSON)); err != nil {
			return fmt.Errorf("inserting arch_org_model: %w", err)
		}
	}

	return nil
}
