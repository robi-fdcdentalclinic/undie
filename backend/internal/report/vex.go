package report

import (
	"fmt"
	"time"

	"github.com/undie/undie/internal/domain"
)

// VEXDocument represents a CycloneDX 1.7 Vulnerability Exploitability eXchange (VEX) document.
type VEXDocument struct {
	BOMFormat       string             `json:"bomFormat"`
	SpecVersion     string             `json:"specVersion"`
	SerialNumber    string             `json:"serialNumber"`
	Version         int                `json:"version"`
	Metadata        VEXMetadata        `json:"metadata"`
	Vulnerabilities []VEXVulnerability `json:"vulnerabilities"`
}

type VEXMetadata struct {
	Timestamp string       `json:"timestamp"`
	Component VEXComponent `json:"component"`
}

type VEXComponent struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

type VEXVulnerability struct {
	ID       string         `json:"id"`
	Analysis VEXAnalysis    `json:"analysis"`
	Affects  []VEXAffectRef `json:"affects,omitempty"`
}

type VEXAnalysis struct {
	State         string `json:"state"`
	Justification string `json:"justification,omitempty"`
	Detail        string `json:"detail,omitempty"`
}

type VEXAffectRef struct {
	Ref string `json:"ref"`
}

// BuildCycloneDXVEX converts SCA alerts for a project/branch into a CycloneDX 1.7 VEX document.
func BuildCycloneDXVEX(projectKey, branchName string, alerts []domain.SCAAlert) VEXDocument {
	vulns := make([]VEXVulnerability, 0, len(alerts))
	for _, a := range alerts {
		id := a.CVEID
		if id == "" {
			id = a.PackageName + "@" + a.PackageVersion
		}
		state := "exploitable"
		justification := ""
		switch a.Status {
		case "RESOLVED":
			state = "resolved"
		case "DISMISSED":
			state = "not_affected"
			justification = "code_not_reachable"
		}
		ref := a.PURL
		if ref == "" {
			ref = fmt.Sprintf("pkg:generic/%s@%s", a.PackageName, a.PackageVersion)
		}
		vulns = append(vulns, VEXVulnerability{
			ID: id,
			Analysis: VEXAnalysis{
				State:         state,
				Justification: justification,
				Detail:        a.Description,
			},
			Affects: []VEXAffectRef{{Ref: ref}},
		})
	}
	return VEXDocument{
		BOMFormat:    "CycloneDX",
		SpecVersion:  "1.7",
		SerialNumber: fmt.Sprintf("urn:uuid:%d", time.Now().UTC().UnixNano()),
		Version:      1,
		Metadata: VEXMetadata{
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Component: VEXComponent{
				Type:    "application",
				Name:    projectKey,
				Version: branchName,
			},
		},
		Vulnerabilities: vulns,
	}
}
