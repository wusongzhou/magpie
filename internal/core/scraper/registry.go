package scraper

import "strings"

// Registry holds all built-in scraping sites.
type Registry struct {
	sites map[string]Site
	order []string
}

func NewRegistry(sites ...Site) *Registry {
	r := &Registry{
		sites: make(map[string]Site, len(sites)),
		order: make([]string, 0, len(sites)),
	}
	for _, s := range sites {
		if s == nil {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(s.Name()))
		if _, exists := r.sites[name]; !exists {
			r.order = append(r.order, name)
		}
		r.sites[name] = s
	}
	return r
}

func (r *Registry) Get(name string) (Site, bool) {
	s, ok := r.sites[strings.ToLower(strings.TrimSpace(name))]
	return s, ok
}

func (r *Registry) List() []Site {
	out := make([]Site, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.sites[name])
	}
	return out
}

// ResolveOrder returns sites in the requested priority order.
// If order is empty, all registered sites are returned in default registration order.
func (r *Registry) ResolveOrder(order []string) []Site {
	if len(order) == 0 {
		return r.List()
	}
	seen := make(map[string]struct{}, len(order))
	out := make([]Site, 0, len(order))
	for _, name := range order {
		key := strings.ToLower(strings.TrimSpace(name))
		if _, dup := seen[key]; dup {
			continue
		}
		if s, ok := r.sites[key]; ok {
			seen[key] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}
