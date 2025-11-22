package edge

import "sync"

// Node represents a user-managed machine reachable over SSH or similar.
type Node struct {
	Name    string
	Address string
	Owner   string
}

// Manager tracks edge nodes in memory. Swap with persistent storage later.
type Manager struct {
	mu    sync.RWMutex
	nodes map[string]Node
}

func NewManager() *Manager {
	return &Manager{nodes: make(map[string]Node)}
}

func (m *Manager) Register(node Node) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nodes[node.Name] = node
}

func (m *Manager) Deregister(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.nodes, name)
}

func (m *Manager) List() []Node {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Node, 0, len(m.nodes))
	for _, node := range m.nodes {
		out = append(out, node)
	}
	return out
}
