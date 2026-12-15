package report

import "testing"

func TestParseCycloneDX17WithCBOMAndVulnerabilities(t *testing.T) {
	raw := []byte(`{
		"bomFormat": "CycloneDX",
		"specVersion": "1.7",
		"serialNumber": "urn:uuid:1234",
		"components": [
			{
				"bom-ref": "pkg:golang/github.com/gin-gonic/gin@1.9.0",
				"type": "library",
				"name": "github.com/gin-gonic/gin",
				"version": "1.9.0",
				"purl": "pkg:golang/github.com/gin-gonic/gin@1.9.0"
			},
			{
				"bom-ref": "crypto-aes-256",
				"type": "cryptographic-asset",
				"name": "AES-256-GCM",
				"cryptoProperties": {
					"assetType": "algorithm",
					"algorithmProperties": {
						"primitive": "ae"
					}
				}
			}
		],
		"vulnerabilities": [
			{
				"id": "CVE-2025-1234",
				"description": "Path traversal in router",
				"cwes": [22],
				"ratings": [{"severity": "high"}],
				"affects": [{"ref": "pkg:golang/github.com/gin-gonic/gin@1.9.0"}]
			}
		]
	}`)

	parsed, err := ParseCycloneDX(raw)
	if err != nil {
		t.Fatalf("ParseCycloneDX failed: %v", err)
	}
	if parsed.SpecVersion != "1.7" {
		t.Fatalf("expected specVersion 1.7, got %s", parsed.SpecVersion)
	}
	if parsed.ComponentCount != 2 || parsed.CryptoAssetCount != 1 {
		t.Fatalf("unexpected counts: components=%d crypto=%d", parsed.ComponentCount, parsed.CryptoAssetCount)
	}
	if parsed.AlgorithmsSummary["ae"] != 1 {
		t.Fatalf("expected algorithm summary ae=1, got %v", parsed.AlgorithmsSummary)
	}
	if len(parsed.Alerts) != 1 {
		t.Fatalf("expected 1 alert, got %d", len(parsed.Alerts))
	}
	alert := parsed.Alerts[0]
	if alert.PackageName != "github.com/gin-gonic/gin" || alert.Severity != "CRITICAL" || alert.CASACategory != "CASA-V12-V13-Files-SSRF" {
		t.Fatalf("unexpected alert: %+v", alert)
	}
	if len(alert.CWEIDs) != 1 || alert.CWEIDs[0] != "CWE-22" {
		t.Fatalf("unexpected CWEIDs: %v", alert.CWEIDs)
	}
}
