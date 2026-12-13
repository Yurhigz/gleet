package fleet

import (
	"slices"
	"sort"
	"strings"
	"time"
)

// StatusFilter restricts agents by their computed active state.
type StatusFilter string

const (
	StatusAll      StatusFilter = "all"
	StatusActive   StatusFilter = "active"
	StatusInactive StatusFilter = "inactive"
)

// AgentDocument models a raw document from Elasticsearch's .fleet-agents index.
type AgentDocument struct {
	ID                string        `json:"id"`
	AgentID           string        `json:"agent_id"`
	PolicyID          string        `json:"policy_id"`
	Active            bool          `json:"active"`
	Status            string        `json:"status"`
	LastCheckin       time.Time     `json:"last_checkin"`
	LastCheckinStatus string        `json:"last_checkin_status"`
	EnrolledAt        time.Time     `json:"enrolled_at"`
	Type              string        `json:"type"`
	LocalMetadata     LocalMetadata `json:"local_metadata"`
}

// LocalMetadata holds host, OS, and Elastic Agent metadata reported by the agent.
type LocalMetadata struct {
	Host    HostMetadata    `json:"host"`
	OS      OSMetadata      `json:"os"`
	Elastic ElasticMetadata `json:"elastic"`
}

// HostMetadata describes the host running the Fleet Agent.
type HostMetadata struct {
	Hostname     string   `json:"hostname"`
	Name         string   `json:"name"`
	IP           []string `json:"ip"`
	Architecture string   `json:"architecture"`
}

// OSMetadata describes the operating system of the host.
type OSMetadata struct {
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Version  string `json:"version"`
	Full     string `json:"full"`
}

// ElasticMetadata describes the Elastic Agent runtime.
type ElasticMetadata struct {
	Agent struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	} `json:"agent"`
}

// PolicyDocument models a raw document from Elasticsearch's .fleet-policies index.
type PolicyDocument struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Description        string `json:"description"`
	Namespace          string `json:"namespace"`
	Revision           int    `json:"revision"`
	DataOutputID       string `json:"data_output_id"`
	MonitoringOutputID string `json:"monitoring_output_id"`
	OutputID           string `json:"output_id"`
}

// EffectiveOutputID returns the primary output ID referenced by the policy.
func (p PolicyDocument) EffectiveOutputID() string {
	if p.DataOutputID != "" {
		return p.DataOutputID
	}
	if p.OutputID != "" {
		return p.OutputID
	}
	return p.MonitoringOutputID
}

// OutputDocument models a raw document from Elasticsearch's .fleet-outputs index.
type OutputDocument struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Type  string   `json:"type"`
	Hosts []string `json:"hosts"`
}

// AgentView is the enriched, UI-ready representation of a Fleet Agent joined with
// its policy and output metadata.
type AgentView struct {
	ID          string
	Hostname    string
	IPs         []string
	OS          string
	Arch        string
	Version     string
	PolicyID    string
	PolicyName  string
	Namespace   string
	OutputID    string
	OutputType  string
	OutputHosts []string
	RawStatus   string
	LastCheckin time.Time
	EnrolledAt  time.Time
	Active      bool
}

// Snapshot holds a point-in-time fetch of Fleet agents and policies.
type Snapshot struct {
	FetchedAt time.Time
	Agents    []AgentView
}

// FilterOptions defines search and filter criteria over AgentView slices.
type FilterOptions struct {
	Query      string
	Status     StatusFilter
	OutputType string
	PolicyID   string
}

// IsActiveAt reports whether lastCheckin is within threshold of now.
func IsActiveAt(lastCheckin, now time.Time, threshold time.Duration) bool {
	if lastCheckin.IsZero() || threshold <= 0 {
		return false
	}
	return now.Sub(lastCheckin) <= threshold
}

// FilterAgents returns agents matching all criteria in opts.
func FilterAgents(agents []AgentView, opts FilterOptions) []AgentView {
	query := strings.ToLower(strings.TrimSpace(opts.Query))
	outputType := strings.ToLower(strings.TrimSpace(opts.OutputType))
	policyID := strings.TrimSpace(opts.PolicyID)

	out := make([]AgentView, 0, len(agents))
	for _, a := range agents {
		switch opts.Status {
		case StatusActive:
			if !a.Active {
				continue
			}
		case StatusInactive:
			if a.Active {
				continue
			}
		}

		if outputType != "" && !strings.EqualFold(a.OutputType, outputType) {
			continue
		}
		if policyID != "" && a.PolicyID != policyID {
			continue
		}
		if query != "" && !matchesQuery(a, query) {
			continue
		}
		out = append(out, a)
	}
	return out
}

func matchesQuery(a AgentView, query string) bool {
	fields := []string{
		a.ID,
		a.Hostname,
		a.OS,
		a.Version,
		a.PolicyID,
		a.PolicyName,
		a.OutputID,
		a.OutputType,
		a.RawStatus,
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), query) {
			return true
		}
	}
	return slices.ContainsFunc(a.IPs, func(ip string) bool {
		return strings.Contains(strings.ToLower(ip), query)
	})
}

// DistinctOutputTypes returns sorted unique output types present in agents.
func DistinctOutputTypes(agents []AgentView) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, a := range agents {
		if a.OutputType == "" {
			continue
		}
		if _, ok := seen[a.OutputType]; !ok {
			seen[a.OutputType] = struct{}{}
			out = append(out, a.OutputType)
		}
	}
	sort.Strings(out)
	return out
}

// DistinctPolicyIDs returns sorted unique policy IDs present in agents.
func DistinctPolicyIDs(agents []AgentView) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, a := range agents {
		if a.PolicyID == "" {
			continue
		}
		if _, ok := seen[a.PolicyID]; !ok {
			seen[a.PolicyID] = struct{}{}
			out = append(out, a.PolicyID)
		}
	}
	sort.Strings(out)
	return out
}
