package elastic

import "gleet/internal/config"

// VersionAdapter encapsulates index names and request conventions that may differ
// across Elasticsearch major versions (8.x and 9.x).
type VersionAdapter interface {
	Version() config.ESVersion
	AgentsIndex() string
	PoliciesIndex() string
	OutputsIndex() string
}

type standardAdapter struct {
	version config.ESVersion
}

func newVersionAdapter(v config.ESVersion) VersionAdapter {
	return standardAdapter{version: v}
}

func (a standardAdapter) Version() config.ESVersion {
	return a.version
}

func (a standardAdapter) AgentsIndex() string {
	return ".fleet-agents"
}

func (a standardAdapter) PoliciesIndex() string {
	return ".fleet-policies"
}

func (a standardAdapter) OutputsIndex() string {
	return ".fleet-outputs"
}
