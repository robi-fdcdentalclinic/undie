package plugins

import (
	"context"
	"testing"

	"github.com/gowok/plugins/cache"
	"github.com/gowok/plugins/opentelemetry/tracer"
	"github.com/gowok/plugins/policy"
	"github.com/gowok/plugins/validator"
	"github.com/undie/undie/internal/config"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func TestPluginsConfigureCacheValidatorPolicyAndTracer(t *testing.T) {
	ctx := context.Background()
	Configure(ctx, config.Config{
		CacheEnabled: true,
	}, nil)

	// Cache (memory / Ristretto)
	c, ok := cache.Cache[string]().Get()
	if !ok {
		t.Fatal("expected default memory cache to be configured")
	}
	if err := c.Set(ctx, "k1", "val1"); err != nil {
		t.Fatalf("cache set failed: %v", err)
	}
	got, err := c.Get(ctx, "k1")
	if err != nil || got != "val1" {
		t.Fatalf("cache get = (%q, %v), want (%q, nil)", got, err, "val1")
	}

	// Validator
	type sampleReq struct {
		Key string `mod:"trim" validate:"required"`
	}
	if vErr := validator.ValidateStruct(&sampleReq{}); vErr.Error() == "" {
		t.Fatal("expected validation error for empty Key")
	}
	if vErr := validator.ValidateStruct(&sampleReq{Key: "demo"}); vErr.Error() != "" {
		t.Fatalf("unexpected validation error: %v", vErr)
	}

	// Policy RBAC
	enf := policy.Enforcer()
	if enf == nil {
		t.Fatal("expected Casbin enforcer")
	}
	if ok, err := enf.Enforce("admin", "oauth", policy.ActionCreate); err != nil || !ok {
		t.Fatalf("expected admin to have oauth CREATE access, got (%v, %v)", ok, err)
	}
	if ok, err := enf.Enforce("admin", "projects", policy.ActionCreate); err != nil || !ok {
		t.Fatalf("expected admin to inherit user projects CREATE access, got (%v, %v)", ok, err)
	}
	if ok, err := enf.Enforce("user", "oauth", policy.ActionCreate); err != nil || ok {
		t.Fatalf("expected user NOT to have oauth CREATE access, got (%v, %v)", ok, err)
	}

	// Tracer
	prev := otel.GetTracerProvider()
	t.Cleanup(func() { otel.SetTracerProvider(prev) })
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample())))
	tCtx, span := tracer.Start(ctx, "test.span")
	defer span.End()
	if tracer.TraceID(tCtx) == "" {
		t.Fatal("expected active OpenTelemetry trace ID")
	}
}
