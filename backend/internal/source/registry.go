package source

// Registry holds all registered source adapters.
type Registry struct {
	*registry
}

// NewRegistry creates an empty source adapter registry.
// Register adapters individually via Register().
func NewRegistry() *Registry {
	return &Registry{registry: newRegistry()}
}

// Register adds an adapter to the registry.
func (r *Registry) Register(a Adapter) {
	r.registry.Register(a)
}

// Get returns the adapter for a provider, or nil.
func (r *Registry) Get(p Provider) Adapter {
	return r.registry.Get(p)
}

// All returns every registered adapter.
func (r *Registry) All() []Adapter {
	return r.registry.All()
}

// Statuses returns configuration status for every registered provider.
func (r *Registry) Statuses() []ProviderStatus {
	return r.registry.Statuses()
}
