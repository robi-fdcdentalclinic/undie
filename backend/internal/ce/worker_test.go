package ce

import (
	"testing"

	"github.com/undie/undie/internal/domain"
)

func TestEvaluateQualityGate(t *testing.T) {
	gate := &domain.QualityGate{
		Name: "Undie way",
		Conditions: []domain.QualityGateCondition{
			{MetricKey: "bugs", Operator: "GT", ErrorThreshold: 0},
			{MetricKey: "coverage", Operator: "LT", ErrorThreshold: 80},
		},
	}

	status, details := EvaluateQualityGate(gate, map[string]float64{
		"bugs":     0,
		"coverage": 85.5,
	})
	if status != domain.QGStatusOK {
		t.Fatalf("expected OK, got %s (%+v)", status, details)
	}

	status, details = EvaluateQualityGate(gate, map[string]float64{
		"bugs":     2,
		"coverage": 72.0,
	})
	if status != domain.QGStatusError {
		t.Fatalf("expected ERROR, got %s", status)
	}
	if len(details) != 2 || details[0].Status != domain.QGStatusError || details[1].Status != domain.QGStatusError {
		t.Fatalf("expected both conditions ERROR, got %+v", details)
	}
}

func TestRatings(t *testing.T) {
	if got := ratingFromSeverity(""); got != 1 {
		t.Fatalf("expected A(1), got %v", got)
	}
	if got := ratingFromSeverity(domain.SeverityBlocker); got != 5 {
		t.Fatalf("expected E(5), got %v", got)
	}
	if got := maintainabilityRating(10, 1000); got != 1 {
		t.Fatalf("expected A(1), got %v", got)
	}
	if got := maintainabilityRating(6000, 100); got != 5 {
		t.Fatalf("expected E(5), got %v", got)
	}
}
