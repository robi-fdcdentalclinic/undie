package report

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ParsedBOM holds the normalized summary and SCA alerts extracted from a CycloneDX 1.4–1.7 document.
type ParsedBOM struct {
	BOMFormat         string
	SpecVersion       string
	SerialNumber      string
	ComponentCount    int
	CryptoAssetCount  int
	AlgorithmsSummary map[string]int
	Alerts            []ParsedSCAAlert
}

// ParsedSCAAlert represents a dependency vulnerability or cryptographic finding extracted from a BOM.
type ParsedSCAAlert struct {
	PackageName    string
	PackageVersion string
	PURL           string
	CVEID          string
	CWEIDs         []string
	CASACategory   string
	Severity       string
	Description    string
}

type cdxDocument struct {
	BOMFormat       string             `json:"bomFormat"`
	SpecVersion     string             `json:"specVersion"`
	SerialNumber    string             `json:"serialNumber"`
	Components      []cdxComponent     `json:"components"`
	Vulnerabilities []cdxVulnerability `json:"vulnerabilities"`
}

type cdxComponent struct {
	BOMRef           string               `json:"bom-ref"`
	Type             string               `json:"type"`
	Name             string               `json:"name"`
	Version          string               `json:"version"`
	PURL             string               `json:"purl"`
	CryptoProperties *cdxCryptoProperties `json:"cryptoProperties"`
}

type cdxCryptoProperties struct {
	AssetType           string                   `json:"assetType"`
	AlgorithmProperties *cdxAlgorithmProperties  `json:"algorithmProperties"`
}

type cdxAlgorithmProperties struct {
	Primitive string `json:"primitive"`
	Variant   string `json:"variant"`
}

type cdxVulnerability struct {
	ID          string      `json:"id"`
	Description string      `json:"description"`
	CWEs        []int       `json:"cwes"`
	Ratings     []cdxRating `json:"ratings"`
	Affects     []cdxAffect `json:"affects"`
}

type cdxRating struct {
	Severity string `json:"severity"`
}

type cdxAffect struct {
	Ref string `json:"ref"`
}

// ParseCycloneDX parses a CycloneDX 1.4–1.7 JSON BOM (including CBOM cryptographic-asset components).
func ParseCycloneDX(raw []byte) (*ParsedBOM, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty BOM payload")
	}
	var doc cdxDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("invalid CycloneDX JSON: %w", err)
	}
	if doc.BOMFormat == "" {
		doc.BOMFormat = "CycloneDX"
	}
	if !strings.EqualFold(doc.BOMFormat, "CycloneDX") {
		return nil, fmt.Errorf("unsupported BOM format %q (expected CycloneDX)", doc.BOMFormat)
	}
	if doc.SpecVersion == "" {
		doc.SpecVersion = "1.7"
	}

	out := &ParsedBOM{
		BOMFormat:         doc.BOMFormat,
		SpecVersion:       doc.SpecVersion,
		SerialNumber:      doc.SerialNumber,
		ComponentCount:    len(doc.Components),
		AlgorithmsSummary: map[string]int{},
	}

	compByRef := make(map[string]cdxComponent, len(doc.Components))
	for _, c := range doc.Components {
		if c.BOMRef != "" {
			compByRef[c.BOMRef] = c
		}
		if strings.EqualFold(c.Type, "cryptographic-asset") {
			out.CryptoAssetCount++
			algo := strings.TrimSpace(c.Name)
			if c.CryptoProperties != nil && c.CryptoProperties.AlgorithmProperties != nil {
				if p := strings.TrimSpace(c.CryptoProperties.AlgorithmProperties.Primitive); p != "" {
					algo = p
				}
			}
			if algo == "" {
				algo = "unknown"
			}
			out.AlgorithmsSummary[algo]++
		}
	}

	for _, v := range doc.Vulnerabilities {
		cwes := make([]string, 0, len(v.CWEs))
		for _, num := range v.CWEs {
			if num > 0 {
				cwes = append(cwes, fmt.Sprintf("CWE-%d", num))
			}
		}
		sev := mapCDXSeverity(v.Ratings)
		casa := mapCASACategory(cwes)

		if len(v.Affects) == 0 {
			out.Alerts = append(out.Alerts, ParsedSCAAlert{
				PackageName:  "unknown",
				CVEID:        v.ID,
				CWEIDs:       cwes,
				CASACategory: casa,
				Severity:     sev,
				Description:  v.Description,
			})
			continue
		}
		for _, aff := range v.Affects {
			comp, ok := compByRef[aff.Ref]
			pkgName := aff.Ref
			pkgVer := ""
			purl := ""
			if ok {
				pkgName = comp.Name
				pkgVer = comp.Version
				purl = comp.PURL
			}
			if pkgName == "" {
				pkgName = "unknown"
			}
			out.Alerts = append(out.Alerts, ParsedSCAAlert{
				PackageName:    pkgName,
				PackageVersion: pkgVer,
				PURL:           purl,
				CVEID:          v.ID,
				CWEIDs:         cwes,
				CASACategory:   casa,
				Severity:       sev,
				Description:    v.Description,
			})
		}
	}

	return out, nil
}

func mapCDXSeverity(ratings []cdxRating) string {
	for _, r := range ratings {
		switch strings.ToLower(strings.TrimSpace(r.Severity)) {
		case "critical":
			return "BLOCKER"
		case "high":
			return "CRITICAL"
		case "medium":
			return "MAJOR"
		case "low":
			return "MINOR"
		case "info", "none":
			return "INFO"
		}
	}
	return "MAJOR"
}

// mapCASACategory maps CWE IDs to OWASP CASA (Cloud Application Security Assessment) categories.
func mapCASACategory(cweIDs []string) string {
	for _, cwe := range cweIDs {
		switch strings.ToUpper(strings.TrimSpace(cwe)) {
		case "CWE-79", "CWE-89", "CWE-78", "CWE-77", "CWE-94", "CWE-502":
			return "CASA-V5-Validation-Sanitization"
		case "CWE-287", "CWE-306", "CWE-798", "CWE-862", "CWE-863":
			return "CASA-V2-V4-Auth-AccessControl"
		case "CWE-327", "CWE-328", "CWE-326", "CWE-330":
			return "CASA-V6-Stored-Cryptography"
		case "CWE-918", "CWE-22", "CWE-434":
			return "CASA-V12-V13-Files-SSRF"
		}
	}
	if len(cweIDs) > 0 {
		return "CASA-General"
	}
	return ""
}
