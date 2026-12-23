package postgres

import (
	"testing"

	"github.com/ozyshield/ozyshield-server/internal/db"
)

func TestIncidentDiagnosisMetaRoundTrip(t *testing.T) {
	action := "docker.start"
	inc := db.Incident{
		Plan:           []string{"Paso 1", "Paso 2"},
		ProposedAction: &action,
		ProposedParams: map[string]string{"container": "supabase-auth"},
		ManualOnly:     false,
	}
	raw := encodeIncidentDiagnosisMeta(inc)
	if string(raw) == "" {
		t.Fatal("expected encoded diagnosis metadata")
	}

	var decoded db.Incident
	applyIncidentDiagnosisMeta(&decoded, raw)
	if len(decoded.Plan) != 2 || decoded.Plan[0] != "Paso 1" {
		t.Fatalf("expected plan roundtrip, got %+v", decoded.Plan)
	}
	if decoded.ProposedAction == nil || *decoded.ProposedAction != action {
		t.Fatalf("expected proposed action %q, got %+v", action, decoded.ProposedAction)
	}
	if decoded.ProposedParams["container"] != "supabase-auth" || decoded.ManualOnly {
		t.Fatalf("unexpected decoded metadata: %+v", decoded)
	}
}

func TestIncidentDiagnosisMetaLegacyFallback(t *testing.T) {
	legacy := []byte(`{"action_id":"vm.start","params":{"vmid":"100"},"manual_only":false}`)
	var decoded db.Incident
	applyIncidentDiagnosisMeta(&decoded, legacy)
	if decoded.ProposedAction == nil || *decoded.ProposedAction != "vm.start" {
		t.Fatalf("expected legacy action_id fallback, got %+v", decoded.ProposedAction)
	}
	if decoded.ProposedParams["vmid"] != "100" {
		t.Fatalf("expected legacy params fallback, got %+v", decoded.ProposedParams)
	}
}

func TestIncidentDiagnosisMetaNullIsNoop(t *testing.T) {
	decoded := db.Incident{ManualOnly: true}
	applyIncidentDiagnosisMeta(&decoded, []byte("null"))
	if !decoded.ManualOnly {
		t.Fatal("null metadata must not mutate the incident")
	}
}

func TestDecodeNodeTelemetryRejectsEmptyAndNormalizesValid(t *testing.T) {
	if decodeNodeTelemetry([]byte("{}")) != nil || decodeNodeTelemetry([]byte("null")) != nil || decodeNodeTelemetry([]byte("not-json")) != nil {
		t.Fatal("expected empty or invalid telemetry to decode to nil")
	}
	raw := []byte(`{"collected_at":"2026-12-23T12:00:00Z","hostname":" vm100 ","cpu_usage_percent":150,"temperatures":[{"zone":"thermal_zone0","celsius":42.5}]}`)
	tel := decodeNodeTelemetry(raw)
	if tel == nil || tel.Hostname != "vm100" || tel.CPUUsagePercent != 100 || len(tel.Temperatures) != 1 {
		t.Fatalf("unexpected decoded telemetry: %+v", tel)
	}
}
