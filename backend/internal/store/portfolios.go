package store

import (
	"context"
	"fmt"
	"math"

	"github.com/undie/undie/internal/domain"
)

func (s *Store) CreatePortfolio(ctx context.Context, key, name, description string, kind ...string) (*domain.Portfolio, error) {
	pfKind := "portfolio"
	if len(kind) > 0 && kind[0] == "application" {
		pfKind = "application"
	}
	var p domain.Portfolio
	err := s.pool.QueryRow(ctx, `
		INSERT INTO portfolios (key, name, description, kind)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, key, name, kind, description, created_at, updated_at
	`, key, name, description, pfKind).Scan(&p.ID, &p.Key, &p.Name, &p.Kind, &p.Description, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, mapErr(err)
	}
	p.Projects = []domain.Project{}
	p.Metrics = map[string]float64{}
	p.Status = domain.QGStatusNone
	return &p, nil
}

func (s *Store) DeletePortfolio(ctx context.Context, key string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM portfolios WHERE key = $1`, key)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) AddProjectToPortfolio(ctx context.Context, portfolioKey, projectKey string) error {
	var pfID, projID string
	if err := s.pool.QueryRow(ctx, `SELECT id::text FROM portfolios WHERE key = $1`, portfolioKey).Scan(&pfID); err != nil {
		return mapErr(err)
	}
	if err := s.pool.QueryRow(ctx, `SELECT id::text FROM projects WHERE key = $1`, projectKey).Scan(&projID); err != nil {
		return mapErr(err)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO portfolio_projects (portfolio_id, project_id) VALUES ($1::uuid, $2::uuid)
		ON CONFLICT DO NOTHING
	`, pfID, projID)
	return mapErr(err)
}

func (s *Store) RemoveProjectFromPortfolio(ctx context.Context, portfolioKey, projectKey string) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM portfolio_projects pp
		USING portfolios pf, projects p
		WHERE pp.portfolio_id = pf.id AND pp.project_id = p.id
		  AND pf.key = $1 AND p.key = $2
	`, portfolioKey, projectKey)
	return mapErr(err)
}

func (s *Store) ListPortfolios(ctx context.Context, user *domain.User, kind ...string) ([]domain.Portfolio, error) {
	kindFilter := ""
	if len(kind) > 0 {
		kindFilter = kind[0]
	}
	rows, err := s.reader().Query(ctx, `
		SELECT id::text, key, name, kind, description, created_at, updated_at
		FROM portfolios
		WHERE ($1 = '' OR kind = $1)
		ORDER BY name ASC
	`, kindFilter)
	if err != nil {
		return nil, fmt.Errorf("listing portfolios: %w", err)
	}
	defer rows.Close()

	list := make([]domain.Portfolio, 0)
	for rows.Next() {
		var pf domain.Portfolio
		if err := rows.Scan(&pf.ID, &pf.Key, &pf.Name, &pf.Kind, &pf.Description, &pf.CreatedAt, &pf.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning portfolio: %w", err)
		}
		pf.Projects = []domain.Project{}
		pf.Metrics = map[string]float64{}
		pf.Status = domain.QGStatusNone
		list = append(list, pf)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating portfolios: %w", err)
	}

	allProjects, err := s.ListProjectsForUser(ctx, user, "", "")
	if err != nil {
		return nil, err
	}
	projByID := make(map[string]domain.Project, len(allProjects))
	for _, pr := range allProjects {
		projByID[pr.ID] = pr
	}

	mapRows, err := s.reader().Query(ctx, `SELECT portfolio_id::text, project_id::text FROM portfolio_projects`)
	if err != nil {
		return nil, fmt.Errorf("loading portfolio memberships: %w", err)
	}
	defer mapRows.Close()

	byPortfolio := make(map[string][]domain.Project)
	for mapRows.Next() {
		var pfID, prID string
		if err := mapRows.Scan(&pfID, &prID); err != nil {
			return nil, fmt.Errorf("scanning portfolio membership: %w", err)
		}
		if pr, ok := projByID[prID]; ok {
			byPortfolio[pfID] = append(byPortfolio[pfID], pr)
		}
	}
	if err := mapRows.Err(); err != nil {
		return nil, fmt.Errorf("iterating portfolio memberships: %w", err)
	}

	for i := range list {
		projects := byPortfolio[list[i].ID]
		if projects != nil {
			list[i].Projects = projects
		}
		rollUpPortfolio(&list[i])
	}
	return list, nil
}

func rollUpPortfolio(pf *domain.Portfolio) {
	if len(pf.Projects) == 0 {
		pf.Status = domain.QGStatusNone
		return
	}
	var loc, bugs, vulns, smells, hotspots, passing int
	var covWeighted, covWeight, dupWeighted, dupWeight float64
	maxRel, maxSec, maxSqale := 1.0, 1.0, 1.0
	status := domain.QGStatusOK

	for _, pr := range pf.Projects {
		switch pr.QualityGateStatus {
		case domain.QGStatusError:
			status = domain.QGStatusError
		case domain.QGStatusOK:
			passing++
		}
		pLOC := pr.Metrics["ncloc"]
		loc += int(pLOC)
		bugs += int(pr.Metrics["bugs"])
		vulns += int(pr.Metrics["vulnerabilities"])
		smells += int(pr.Metrics["code_smells"])
		hotspots += int(pr.Metrics["security_hotspots_to_review"])
		w := math.Max(pLOC, 1)
		covWeighted += pr.Metrics["coverage"] * w
		covWeight += w
		dupWeighted += pr.Metrics["duplicated_lines_density"] * w
		dupWeight += w
		if r := pr.Metrics["reliability_rating"]; r > maxRel {
			maxRel = r
		}
		if r := pr.Metrics["security_rating"]; r > maxSec {
			maxSec = r
		}
		if r := pr.Metrics["sqale_rating"]; r > maxSqale {
			maxSqale = r
		}
	}

	pf.Status = status
	pf.Metrics = map[string]float64{
		"projects":                   float64(len(pf.Projects)),
		"passing_projects":           float64(passing),
		"ncloc":                      float64(loc),
		"bugs":                       float64(bugs),
		"vulnerabilities":            float64(vulns),
		"code_smells":                float64(smells),
		"security_hotspots_to_review": float64(hotspots),
		"reliability_rating":         maxRel,
		"security_rating":            maxSec,
		"sqale_rating":               maxSqale,
		"coverage":                   math.Round((covWeighted/math.Max(covWeight, 1))*10) / 10,
		"duplicated_lines_density":   math.Round((dupWeighted/math.Max(dupWeight, 1))*10) / 10,
	}
}
