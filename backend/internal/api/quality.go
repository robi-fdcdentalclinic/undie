package api

import (
	"net/http"
	"strings"

	"github.com/gowok/gowok/web"
	"github.com/undie/undie/internal/domain"
)

func (s *Server) handleListQualityGates(ctx *web.Ctx) error {
	gates, err := cachedOrLoad(ctx, "qualitygates:list", func() ([]domain.QualityGate, error) {
		return s.store.ListQualityGates(ctx)
	})
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"qualitygates": gates})
	return nil
}

func (s *Server) handleShowQualityGate(ctx *web.Ctx) error {
	idOrName := strings.TrimSpace(ctx.Req().Query("id"))
	if idOrName == "" {
		idOrName = strings.TrimSpace(ctx.Req().Query("name"))
	}
	if idOrName == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "id or name is required"})
		return nil
	}
	gate, err := s.store.GetQualityGate(ctx, idOrName)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"qualitygate": gate})
	return nil
}

func (s *Server) handleCreateQualityGate(ctx *web.Ctx) error {
	var req struct {
		Name string `json:"name" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	gate, err := s.store.CreateQualityGate(ctx, req.Name)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "qualitygates:list")
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"qualitygate": gate})
	return nil
}

func (s *Server) handleDeleteQualityGate(ctx *web.Ctx) error {
	var req struct {
		ID string `json:"id" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.DeleteQualityGate(ctx, req.ID); err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "qualitygates:list")
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}

func (s *Server) handleSetDefaultQualityGate(ctx *web.Ctx) error {
	var req struct {
		ID string `json:"id" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.SetDefaultQualityGate(ctx, req.ID); err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "qualitygates:list")
	ctx.Res().JSON(map[string]any{"default": true})
	return nil
}

func (s *Server) handleCreateGateCondition(ctx *web.Ctx) error {
	var req struct {
		GateID    string  `json:"gateId" mod:"trim" validate:"required"`
		Metric    string  `json:"metric" mod:"trim" validate:"required"`
		Operator  string  `json:"op" mod:"trim" validate:"required"`
		Threshold float64 `json:"error"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	op := strings.ToUpper(req.Operator)
	if op != "GT" && op != "LT" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "op must be GT or LT"})
		return nil
	}
	cond, err := s.store.UpsertQualityGateCondition(ctx, req.GateID, req.Metric, op, req.Threshold)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "qualitygates:list")
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"condition": cond})
	return nil
}

func (s *Server) handleDeleteGateCondition(ctx *web.Ctx) error {
	var req struct {
		ID string `json:"id" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.DeleteQualityGateCondition(ctx, req.ID); err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "qualitygates:list")
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}

func (s *Server) handleSelectProjectGate(ctx *web.Ctx) error {
	var req struct {
		Project string  `json:"project" mod:"trim" validate:"required"`
		GateID  *string `json:"gateId"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if !s.checkProjectAccess(ctx, req.Project, "admin") {
		return nil
	}
	if err := s.store.AssignProjectQualityGate(ctx, req.Project, req.GateID); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"updated": true})
	return nil
}

func (s *Server) handleSearchRules(ctx *web.Ctx) error {
	q := strings.TrimSpace(ctx.Req().Query("q"))
	lang := strings.TrimSpace(ctx.Req().Query("language"))
	rtype := strings.TrimSpace(ctx.Req().Query("type"))
	sev := strings.TrimSpace(ctx.Req().Query("severity"))

	var (
		rules []domain.Rule
		err   error
	)
	if q == "" && lang == "" && rtype == "" && sev == "" {
		rules, err = cachedOrLoad(ctx, "rules:all", func() ([]domain.Rule, error) {
			return s.store.SearchRules(ctx, "", "", "", "")
		})
	} else {
		rules, err = s.store.SearchRules(ctx, q, lang, rtype, sev)
	}
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"rules": rules})
	return nil
}

func (s *Server) handleCreateRule(ctx *web.Ctx) error {
	var req domain.Rule
	if !validateJSON(ctx, &req) {
		return nil
	}
	req.Key = strings.TrimSpace(req.Key)
	req.Name = strings.TrimSpace(req.Name)
	req.Severity = strings.ToUpper(strings.TrimSpace(req.Severity))
	req.IssueType = strings.ToUpper(strings.TrimSpace(req.IssueType))
	if req.Key == "" || req.Name == "" || !domain.ValidSeverities[req.Severity] || !domain.ValidIssueTypes[req.IssueType] {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "valid key, name, severity, and issueType are required"})
		return nil
	}
	r, err := s.store.CreateRule(ctx, req)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "rules:all")
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"rule": r})
	return nil
}

func (s *Server) handleListProfiles(ctx *web.Ctx) error {
	lang := strings.TrimSpace(ctx.Req().Query("language"))
	var (
		profiles []domain.QualityProfile
		err      error
	)
	if lang == "" {
		profiles, err = cachedOrLoad(ctx, "profiles:all", func() ([]domain.QualityProfile, error) {
			return s.store.ListQualityProfiles(ctx, "")
		})
	} else {
		profiles, err = s.store.ListQualityProfiles(ctx, lang)
	}
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"profiles": profiles})
	return nil
}

func (s *Server) handleListProfileRules(ctx *web.Ctx) error {
	profileID := strings.TrimSpace(ctx.Req().Query("profileId"))
	if profileID == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "profileId is required"})
		return nil
	}
	rules, err := s.store.ListProfileRules(ctx, profileID)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"rules": rules})
	return nil
}

func (s *Server) handleCreateProfile(ctx *web.Ctx) error {
	var req struct {
		Name     string  `json:"name" mod:"trim" validate:"required"`
		Language string  `json:"language" mod:"trim" validate:"required"`
		ParentID *string `json:"parentId"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	p, err := s.store.CreateQualityProfile(ctx, req.Name, req.Language, req.ParentID)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "profiles:all")
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"profile": p})
	return nil
}

func (s *Server) handleExportProfile(ctx *web.Ctx) error {
	id := strings.TrimSpace(ctx.Req().Query("profileId"))
	if id == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "profileId is required"})
		return nil
	}
	exp, err := s.store.ExportQualityProfile(ctx, id)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(exp)
	return nil
}

func (s *Server) handleImportProfile(ctx *web.Ctx) error {
	var req domain.QualityProfileExport
	if !validateJSON(ctx, &req) {
		return nil
	}
	p, err := s.store.ImportQualityProfile(ctx, req)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "profiles:all")
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"profile": p})
	return nil
}

func (s *Server) handleListProjectProfiles(ctx *web.Ctx) error {
	key := strings.TrimSpace(ctx.Req().Query("project"))
	if key == "" {
		ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "project is required"})
		return nil
	}
	if !s.checkProjectAccess(ctx, key, "browse") {
		return nil
	}
	items, err := s.store.ListProjectQualityProfiles(ctx, key)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"assignments": items})
	return nil
}

func (s *Server) handleSelectProjectProfile(ctx *web.Ctx) error {
	var req struct {
		Project   string `json:"project" mod:"trim" validate:"required"`
		Language  string `json:"language" mod:"trim" validate:"required"`
		ProfileID string `json:"profileId" mod:"trim"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if !s.checkProjectAccess(ctx, req.Project, "admin") {
		return nil
	}
	if err := s.store.AssignProjectQualityProfile(ctx, req.Project, req.Language, req.ProfileID); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"updated": true})
	return nil
}

func (s *Server) handleSetDefaultProfile(ctx *web.Ctx) error {
	var req struct {
		ProfileID string `json:"profileId" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.SetDefaultQualityProfile(ctx, req.ProfileID); err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "profiles:all")
	ctx.Res().JSON(map[string]any{"default": true})
	return nil
}

func (s *Server) handleActivateProfileRule(ctx *web.Ctx) error {
	var req struct {
		ProfileID string  `json:"profileId" mod:"trim" validate:"required"`
		RuleKey   string  `json:"ruleKey" mod:"trim" validate:"required"`
		Severity  *string `json:"severity"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if req.Severity != nil {
		sVal := strings.ToUpper(strings.TrimSpace(*req.Severity))
		if sVal == "" {
			req.Severity = nil
		} else if !domain.ValidSeverities[sVal] {
			ctx.Res().Status(http.StatusBadRequest).JSON(map[string]any{"error": "invalid severity"})
			return nil
		} else {
			req.Severity = &sVal
		}
	}
	if err := s.store.SetProfileRule(ctx, req.ProfileID, req.RuleKey, true, req.Severity); err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "profiles:all")
	ctx.Res().JSON(map[string]any{"active": true})
	return nil
}

func (s *Server) handleDeactivateProfileRule(ctx *web.Ctx) error {
	var req struct {
		ProfileID string `json:"profileId" mod:"trim" validate:"required"`
		RuleKey   string `json:"ruleKey" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.SetProfileRule(ctx, req.ProfileID, req.RuleKey, false, nil); err != nil {
		return writeDomainErr(ctx, err)
	}
	invalidateCache(ctx, "profiles:all")
	ctx.Res().JSON(map[string]any{"active": false})
	return nil
}
