package api

import "context"

// System health for the admin Overview (ADR 0043).

func (h *Handlers) GetSystemHealth(ctx context.Context, _ GetSystemHealthRequestObject) (GetSystemHealthResponseObject, error) {
	s, err := h.S.Health.Health(ctx)
	if err != nil {
		return nil, err
	}
	out := GetSystemHealth200JSONResponse{CheckedAt: s.CheckedAt, Monitoring: s.Monitoring,
		Incidents: make([]Incident, len(s.Incidents)), Components: make([]HealthComponent, len(s.Components))}
	for i, x := range s.Incidents {
		out.Incidents[i] = Incident{Name: x.Name, Severity: x.Severity, State: IncidentState(x.State), Summary: x.Summary, Runbook: x.Runbook, Since: x.Since}
	}
	for i, c := range s.Components {
		out.Components[i] = HealthComponent{Name: c.Name, Status: HealthComponentStatus(c.Status), Detail: c.Detail, LatencyMs: c.LatencyMS}
	}
	return out, nil
}
