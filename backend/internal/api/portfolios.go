package api

import (
	"net/http"
	"strings"

	"github.com/gowok/gowok/web"
)

func (s *Server) handleListPortfolios(ctx *web.Ctx) error {
	kind := strings.TrimSpace(ctx.Req().Query("kind"))
	items, err := s.store.ListPortfolios(ctx, currentUser(ctx), kind)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"portfolios": items})
	return nil
}

func (s *Server) handleCreatePortfolio(ctx *web.Ctx) error {
	var req struct {
		Key         string `json:"key" mod:"trim" validate:"required"`
		Name        string `json:"name" mod:"trim"`
		Kind        string `json:"kind" mod:"trim"`
		Description string `json:"description" mod:"trim"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	name := req.Name
	if name == "" {
		name = req.Key
	}
	pf, err := s.store.CreatePortfolio(ctx, req.Key, name, req.Description, req.Kind)
	if err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().Status(http.StatusCreated).JSON(map[string]any{"portfolio": pf})
	return nil
}

func (s *Server) handleDeletePortfolio(ctx *web.Ctx) error {
	var req struct {
		Key string `json:"key" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.DeletePortfolio(ctx, req.Key); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"deleted": true})
	return nil
}

func (s *Server) handlePortfolioAddProject(ctx *web.Ctx) error {
	var req struct {
		Portfolio string `json:"portfolio" mod:"trim" validate:"required"`
		Project   string `json:"project" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.AddProjectToPortfolio(ctx, req.Portfolio, req.Project); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"added": true})
	return nil
}

func (s *Server) handlePortfolioRemoveProject(ctx *web.Ctx) error {
	var req struct {
		Portfolio string `json:"portfolio" mod:"trim" validate:"required"`
		Project   string `json:"project" mod:"trim" validate:"required"`
	}
	if !validateJSON(ctx, &req) {
		return nil
	}
	if err := s.store.RemoveProjectFromPortfolio(ctx, req.Portfolio, req.Project); err != nil {
		return writeDomainErr(ctx, err)
	}
	ctx.Res().JSON(map[string]any{"removed": true})
	return nil
}
