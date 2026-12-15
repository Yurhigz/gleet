package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"gleet/internal/elastic"
)

// SearchClient abstracts the Elasticsearch operations needed by the Fleet service.
type SearchClient interface {
	Adapter() elastic.VersionAdapter
	SearchAll(ctx context.Context, index string, query any, batchSize int) ([]elastic.SearchDocument, error)
}

// Service fetches Fleet agents, policies, and outputs from Elasticsearch and joins them.
type Service struct {
	client          SearchClient
	activeThreshold time.Duration
}

// NewService creates a Fleet Service with the given SearchClient and active threshold.
// If activeThreshold <= 0, it defaults to 1 hour.
func NewService(client SearchClient, activeThreshold time.Duration) *Service {
	if activeThreshold <= 0 {
		activeThreshold = time.Hour
	}
	return &Service{
		client:          client,
		activeThreshold: activeThreshold,
	}
}

// FetchSnapshot queries .fleet-agents, .fleet-policies, and optionally .fleet-outputs,
// then joins them into a sorted Snapshot evaluated at now.
func (s *Service) FetchSnapshot(ctx context.Context, now time.Time) (Snapshot, error) {
	adapter := s.client.Adapter()

	agentDocs, err := s.client.SearchAll(ctx, adapter.AgentsIndex(), nil, 1000)
	if err != nil {
		return Snapshot{}, fmt.Errorf("search %s: %w", adapter.AgentsIndex(), err)
	}

	policyDocs, err := s.client.SearchAll(ctx, adapter.PoliciesIndex(), nil, 1000)
	if err != nil {
		return Snapshot{}, fmt.Errorf("search %s: %w", adapter.PoliciesIndex(), err)
	}

	outputsByID, err := s.fetchOutputs(ctx, adapter.OutputsIndex())
	if err != nil {
		return Snapshot{}, err
	}

	policiesByID := make(map[string]PolicyDocument, len(policyDocs))
	for _, doc := range policyDocs {
		var p PolicyDocument
		if err := json.Unmarshal(doc.Source, &p); err != nil {
			return Snapshot{}, fmt.Errorf("decode policy %s: %w", doc.ID, err)
		}
		if p.ID == "" {
			p.ID = doc.ID
		}
		policiesByID[p.ID] = p
	}

	agents := make([]AgentView, 0, len(agentDocs))
	for _, doc := range agentDocs {
		var a AgentDocument
		if err := json.Unmarshal(doc.Source, &a); err != nil {
			return Snapshot{}, fmt.Errorf("decode agent %s: %w", doc.ID, err)
		}
		view := buildAgentView(doc.ID, a, policiesByID, outputsByID, now, s.activeThreshold)
		agents = append(agents, view)
	}

	sort.Slice(agents, func(i, j int) bool {
		if agents[i].Hostname != agents[j].Hostname {
			return agents[i].Hostname < agents[j].Hostname
		}
		return agents[i].ID < agents[j].ID
	})

	return Snapshot{
		FetchedAt: now,
		Agents:    agents,
	}, nil
}

func (s *Service) fetchOutputs(ctx context.Context, index string) (map[string]OutputDocument, error) {
	docs, err := s.client.SearchAll(ctx, index, nil, 1000)
	if err != nil {
		var apiErr *elastic.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
			return map[string]OutputDocument{}, nil
		}
		return nil, fmt.Errorf("search %s: %w", index, err)
	}

	outputs := make(map[string]OutputDocument, len(docs))
	for _, doc := range docs {
		var o OutputDocument
		if err := json.Unmarshal(doc.Source, &o); err != nil {
			return nil, fmt.Errorf("decode output %s: %w", doc.ID, err)
		}
		if o.ID == "" {
			o.ID = doc.ID
		}
		outputs[o.ID] = o
	}
	return outputs, nil
}

func buildAgentView(
	docID string,
	a AgentDocument,
	policies map[string]PolicyDocument,
	outputs map[string]OutputDocument,
	now time.Time,
	threshold time.Duration,
) AgentView {
	id := firstNonEmpty(a.AgentID, a.ID, a.LocalMetadata.Elastic.Agent.ID, docID)
	hostname := firstNonEmpty(a.LocalMetadata.Host.Hostname, a.LocalMetadata.Host.Name, id)
	osName := firstNonEmpty(a.LocalMetadata.OS.Full, a.LocalMetadata.OS.Name, a.LocalMetadata.OS.Platform)
	rawStatus := firstNonEmpty(a.Status, a.LastCheckinStatus)

	view := AgentView{
		ID:          id,
		Hostname:    hostname,
		IPs:         a.LocalMetadata.Host.IP,
		OS:          osName,
		Arch:        a.LocalMetadata.Host.Architecture,
		Version:     a.LocalMetadata.Elastic.Agent.Version,
		PolicyID:    a.PolicyID,
		RawStatus:   rawStatus,
		LastCheckin: a.LastCheckin,
		EnrolledAt:  a.EnrolledAt,
		Active:      IsActiveAt(a.LastCheckin, now, threshold),
	}

	if policy, ok := policies[a.PolicyID]; ok {
		view.PolicyName = policy.Name
		view.Namespace = policy.Namespace
		view.OutputID = policy.EffectiveOutputID()
		if out, ok := outputs[view.OutputID]; ok {
			view.OutputType = out.Type
			view.OutputHosts = out.Hosts
		} else {
			view.OutputType = inferOutputType(view.OutputID)
		}
	}

	return view
}

func inferOutputType(outputID string) string {
	lower := strings.ToLower(outputID)
	switch {
	case lower == "", strings.Contains(lower, "default"), strings.Contains(lower, "elasticsearch"):
		if outputID == "" {
			return ""
		}
		return "elasticsearch"
	case strings.Contains(lower, "logstash"):
		return "logstash"
	case strings.Contains(lower, "kafka"):
		return "kafka"
	default:
		return "unknown"
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
