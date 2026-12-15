package api

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/domain"
	"github.com/undie/undie/internal/store"
)

func (s *Server) handleListProjects(ctx *web.Ctx) error {
	q := ctx.Req().URL.Query()
	filter := store.ProjectFilter{
		Query:        ctx.Req().Query("q"),
		QGStatuses:   splitCSV(strings.Join(q["qualityGateStatus"], ",")),
		Visibilities: splitCSV(strings.Join(q["visibility"], ",")),
		Keys:         splitCSV(strings.Join(q["projects"], ",")),
	}
	projects, err := s.store.ListProjectsForUserFiltered(ctx, currentUser(ctx), filter)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"projects": projects})
	return nil
}

func (s *Server) handleProjectOverview(ctx *web.Ctx) error {
	key := strings.TrimSpace(ctx.Req().Query("project"))
	branchName := strings.TrimSpace(ctx.Req().Query("branch"))
	if key == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project query parameter is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, key, "browse") {
		return nil
	}

	proj, err := s.store.GetProjectByKey(ctx, key)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	branches, err := s.store.ListProjectBranches(ctx, key)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	branch, err := s.store.GetBranch(ctx, key, branchName)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	analyses, err := s.store.ListProjectAnalyses(ctx, key, branch.Name)
	if err != nil {
		return writeDomainErr(ctx, err)
	}

	measures := map[string]float64{}
	var latestAnalysis *domain.Analysis
	if len(analyses) > 0 {
		latestAnalysis = &analyses[0]
		if m, err := s.store.GetAnalysisProjectMeasures(ctx, latestAnalysis.ID); err == nil {
			measures = m
		}
	}

	issueCounts, _ := s.store.GetBranchIssueCounts(ctx, branch.ID)

	ctx.Res().JSON(map[string]any{
		"project":        proj,
		"branch":         branch,
		"branches":       branches,
		"measures":       measures,
		"issueCounts":    issueCounts,
		"latestAnalysis": latestAnalysis,
		"analyses":       analyses,
	})
	return nil
}

func (s *Server) handleCreateProject(ctx *web.Ctx) error {
	var req struct {
		Key           string `json:"key" mod:"trim" validate:"required"`
		Name          string `json:"name" mod:"trim"`
		Description   string `json:"description" mod:"trim"`
		Visibility    string `json:"visibility" mod:"trim"`
		DefaultBranch string `json:"defaultBranch" mod:"trim"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	name := req.Name
	if name == "" {
		name = req.Key
	}

	proj, err := s.store.CreateProject(ctx, req.Key, name, req.Description, req.Visibility, req.DefaultBranch)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		_ = s.store.AddProjectPermission(ctx, proj.Key, u.Login, "admin")
		s.store.RecordAudit(ctx, u.Login, "project.create", "project", proj.Key, nil)
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"project": proj})
	return nil
}

func (s *Server) handleDeleteProject(ctx *web.Ctx) error {
	var req struct {
		Project string `json:"project" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.DeleteProject(ctx, req.Project); err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		s.store.RecordAudit(ctx, u.Login, "project.delete", "project", req.Project, nil)
	}
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}

func (s *Server) handleSetNewCodePeriod(ctx *web.Ctx) error {
	var req struct {
		Project string `json:"project" mod:"trim" validate:"required"`
		Type    string `json:"type" mod:"trim" validate:"required"`
		Value   string `json:"value" mod:"trim"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	pType := strings.ToUpper(req.Type)
	if pType != "PREVIOUS_VERSION" && pType != "NUMBER_OF_DAYS" && pType != "REFERENCE_BRANCH" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "invalid new code period type"})
		return nil
	}
	if !s.checkProjectAccess(ctx, req.Project, "admin") {
		return nil
	}
	if err := s.store.SetProjectNewCodePeriod(ctx, req.Project, pType, req.Value); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"updated": true})
	return nil
}

func (s *Server) handleListBranches(ctx *web.Ctx) error {
	key := strings.TrimSpace(ctx.Req().Query("project"))
	if key == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, key, "browse") {
		return nil
	}
	branches, err := s.store.ListProjectBranches(ctx, key)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"branches": branches})
	return nil
}

func (s *Server) handleDeleteBranch(ctx *web.Ctx) error {
	var req struct {
		Project string `json:"project" mod:"trim" validate:"required"`
		Branch  string `json:"branch" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if !s.checkProjectAccess(ctx, req.Project, "admin") {
		return nil
	}
	if err := s.store.DeleteProjectBranch(ctx, req.Project, req.Branch); err != nil {
		return writeDomainErr(ctx, err)
	}
	if u := currentUser(ctx); u != nil {
		s.store.RecordAudit(ctx, u.Login, "branch.delete", "project", req.Project, map[string]string{"branch": req.Branch})
	}
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}

func (s *Server) handleCompareBranches(ctx *web.Ctx) error {
	key := strings.TrimSpace(ctx.Req().Query("project"))
	source := strings.TrimSpace(ctx.Req().Query("source"))
	target := strings.TrimSpace(ctx.Req().Query("target"))
	if key == "" || source == "" || target == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project, source, and target are required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, key, "browse") {
		return nil
	}
	comparison, err := s.store.CompareProjectBranches(ctx, key, source, target)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"comparison": comparison})
	return nil
}

func (s *Server) handleComponentTree(ctx *web.Ctx) error {
	key := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	q := strings.TrimSpace(ctx.Req().Query("q"))
	if key == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, key, "browse") {
		return nil
	}
	qualifiers, shortCircuit := resolveComponentQualifiers(ctx.Req().URL.Query())
	if shortCircuit {
		ctx.Res().JSON(map[string]any{"components": []domain.Component{}})
		return nil
	}
	items, err := s.store.GetComponentTree(ctx, key, branch, q, qualifiers...)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"components": items})
	return nil
}

func (s *Server) handleComponentHashes(ctx *web.Ctx) error {
	key := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	if key == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, key, "browse") {
		return nil
	}
	hashes, err := s.store.GetComponentHashes(ctx, key, branch)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"hashes": hashes})
	return nil
}

func (s *Server) handleSourceShow(ctx *web.Ctx) error {
	key := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	file := strings.TrimSpace(ctx.Req().Query("file"))
	if key == "" || file == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project and file are required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, key, "browse") {
		return nil
	}
	if _, err := s.store.GetBranch(ctx, key, branch); err != nil {
		return writeDomainErr(ctx, err)
	}
	comp, lines, err := s.store.GetComponentSource(ctx, key, branch, file)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return writeDomainErr(ctx, err)
	}
	filePathForIssues := file
	if comp != nil && comp.Path != "" {
		filePathForIssues = comp.Path
	}
	issues, _, err := s.store.SearchIssues(ctx, store.IssueFilter{
		ProjectKey: key,
		Branch:     branch,
		FilePath:   filePathForIssues,
		Limit:      200,
	})
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	if comp == nil || comp.SourceText == "" {
		ctx.Res().JSON(map[string]any{
			"status":          "not-available",
			"sourceAvailable": false,
			"component":       comp,
			"lines":           []string{},
			"issues":          issues,
		})
		return nil
	}
	ctx.Res().JSON(map[string]any{
		"status":          "available",
		"sourceAvailable": true,
		"component":       comp,
		"lines":           lines,
		"issues":          issues,
	})
	return nil
}

func (s *Server) handleMeasuresComponent(ctx *web.Ctx) error {
	key := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	if !s.checkProjectAccess(ctx, key, "browse") {
		return nil
	}
	b, err := s.store.GetBranch(ctx, key, branch)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	measures := map[string]float64{}
	if b.LastAnalysisID != nil && *b.LastAnalysisID != "" {
		measures, err = s.store.GetAnalysisProjectMeasures(ctx, *b.LastAnalysisID)
		if err != nil {
			return writeDomainErr(ctx, err)
		}
	}
	ctx.Res().JSON(map[string]any{
		"project":  key,
		"branch":   b.Name,
		"measures": measures,
	})
	return nil
}

func (s *Server) handleMeasuresHistory(ctx *web.Ctx) error {
	key := strings.TrimSpace(ctx.Req().Query("project"))
	branch := strings.TrimSpace(ctx.Req().Query("branch"))
	if !s.checkProjectAccess(ctx, key, "browse") {
		return nil
	}
	history, err := s.store.GetMeasureHistory(ctx, key, branch)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"history": history})
	return nil
}

// resolveComponentQualifiers computes the effective qualifier filter from `qualifiers` and `scopes`.
// Returns shortCircuit=true when either filter is explicitly empty or their intersection is empty (SONAR-33742).
func resolveComponentQualifiers(qp url.Values) ([]string, bool) {
	qualifiers := splitCSV(strings.Join(qp["qualifiers"], ","))
	scopes := splitCSV(strings.Join(qp["scopes"], ","))
	if (qp.Has("qualifiers") && len(qualifiers) == 0) || (qp.Has("scopes") && len(scopes) == 0) {
		return nil, true
	}
	if len(qualifiers) == 0 {
		return scopes, false
	}
	if len(scopes) == 0 {
		return qualifiers, false
	}
	scopeSet := make(map[string]bool, len(scopes))
	for _, sc := range scopes {
		scopeSet[sc] = true
	}
	var out []string
	for _, q := range qualifiers {
		if scopeSet[q] {
			out = append(out, q)
		}
	}
	return out, len(out) == 0
}
