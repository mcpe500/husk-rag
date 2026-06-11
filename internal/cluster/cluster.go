package cluster

import (
	"math"
	"sort"
)

// Config tunes the online clustering behavior.
type Config struct {
	Theta         float64 // max cosine distance to join an existing cluster
	TopN          int     // clusters returned per query (recall-safe routing)
	FlatThreshold int     // below this total member count, signal flat scan
}

type clusterState struct {
	id       int64
	centroid []float32 // kept L2-normalized
	dataType string
	members  int
}

// Manager implements Leader-Follower online clustering with recall-safe
// top-N query routing. It is in-memory; persistence is handled by the caller.
type Manager struct {
	cfg      Config
	clusters []*clusterState
	nextID   int64
	total    int
}

func NewManager(cfg Config) *Manager {
	if cfg.TopN <= 0 {
		cfg.TopN = 3
	}
	return &Manager{cfg: cfg, nextID: 1}
}

// Route assigns a vector to the nearest same-type cluster within Theta, or
// spawns a new cluster. Returns the cluster id and whether it was spawned.
func (m *Manager) Route(vec []float32, dataType string) (int64, bool) {
	best, bestDist := m.nearest(vec, dataType)
	if best != nil && bestDist <= m.cfg.Theta {
		m.join(best, vec)
		m.total++
		return best.id, false
	}
	cs := &clusterState{
		id:       m.nextID,
		centroid: normalizeCopy(vec),
		dataType: dataType,
		members:  1,
	}
	m.nextID++
	m.clusters = append(m.clusters, cs)
	m.total++
	return cs.id, true
}

func (m *Manager) join(cs *clusterState, vec []float32) {
	// running-average centroid, then re-normalize for cosine routing
	n := float64(cs.members)
	for i := range cs.centroid {
		cs.centroid[i] = float32((float64(cs.centroid[i])*n + float64(vec[i])) / (n + 1))
	}
	normalizeInPlace(cs.centroid)
	cs.members++
}

// nearest returns the closest same-type cluster and its cosine distance.
func (m *Manager) nearest(vec []float32, dataType string) (*clusterState, float64) {
	var best *clusterState
	bestDist := math.Inf(1)
	for _, cs := range m.clusters {
		if cs.dataType != dataType {
			continue
		}
		d := cosineDist(vec, cs.centroid)
		if d < bestDist {
			bestDist = d
			best = cs
		}
	}
	return best, bestDist
}

// QueryClusters returns the top-N nearest cluster ids for a query vector.
// Returns nil when the total member count is below FlatThreshold, signaling
// the caller to perform a flat scan (maximum recall on small datasets).
func (m *Manager) QueryClusters(vec []float32, dataType string) []int64 {
	if m.total < m.cfg.FlatThreshold {
		return nil
	}
	type cd struct {
		id   int64
		dist float64
	}
	var cands []cd
	for _, cs := range m.clusters {
		if dataType != "" && cs.dataType != dataType {
			continue
		}
		cands = append(cands, cd{cs.id, cosineDist(vec, cs.centroid)})
	}
	if len(cands) == 0 {
		return nil
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].dist == cands[j].dist {
			return cands[i].id < cands[j].id
		}
		return cands[i].dist < cands[j].dist
	})
	n := m.cfg.TopN
	if n > len(cands) {
		n = len(cands)
	}
	out := make([]int64, n)
	for i := 0; i < n; i++ {
		out[i] = cands[i].id
	}
	return out
}

// Info is a read-only snapshot of a cluster's state.
type Info struct {
	ID       int64
	Centroid []float32
	DataType string
	Members  int
}

// Get returns a snapshot of a cluster by id.
func (m *Manager) Get(id int64) (Info, bool) {
	for _, cs := range m.clusters {
		if cs.id == id {
			return Info{ID: cs.id, Centroid: cs.centroid, DataType: cs.dataType, Members: cs.members}, true
		}
	}
	return Info{}, false
}

// Load restores a cluster directly (used for warm-start from storage).
func (m *Manager) Load(id int64, centroid []float32, dataType string, members int) {
	m.clusters = append(m.clusters, &clusterState{
		id: id, centroid: normalizeCopy(centroid), dataType: dataType, members: members,
	})
	if id >= m.nextID {
		m.nextID = id + 1
	}
	m.total += members
}

// MemberCount returns the number of members in a cluster (0 if not found).
func (m *Manager) MemberCount(id int64) int {
	for _, cs := range m.clusters {
		if cs.id == id {
			return cs.members
		}
	}
	return 0
}

// Decrement reduces a cluster's member count by n. If the count drops to zero
// or below, the cluster is removed entirely. m.total is adjusted accordingly.
func (m *Manager) Decrement(id int64, n int) {
	for i, cs := range m.clusters {
		if cs.id == id {
			actual := n
			if actual > cs.members {
				actual = cs.members
			}
			cs.members -= actual
			m.total -= actual
			if m.total < 0 {
				m.total = 0
			}
			if cs.members <= 0 {
				m.clusters = append(m.clusters[:i], m.clusters[i+1:]...)
			}
			return
		}
	}
}

// Centroid returns the (normalized) centroid of a cluster, or nil.
func (m *Manager) Centroid(id int64) []float32 {
	for _, cs := range m.clusters {
		if cs.id == id {
			return cs.centroid
		}
	}
	return nil
}

// Total returns the total number of members across all clusters.
func (m *Manager) Total() int { return m.total }

func (m *Manager) SnapshotMembers() map[int64]int {
	snap := make(map[int64]int, len(m.clusters))
	for _, cs := range m.clusters {
		snap[cs.id] = cs.members
	}
	return snap
}

// RestoreSnapshot rolls back the cluster manager to a prior SnapshotMembers state.
// centroids provides centroids for clusters that may have been deleted during rollback.
func (m *Manager) RestoreSnapshot(snap map[int64]int, centroids map[int64][]float32, dataType string) {
	// Remove clusters that were newly created (not in snap).
	filtered := m.clusters[:0:len(m.clusters)]
	for _, cs := range m.clusters {
		if _, ok := snap[cs.id]; ok {
			filtered = append(filtered, cs)
		}
	}
	m.clusters = filtered
	// Restore member counts; re-add clusters that were deleted.
	for id, count := range snap {
		found := false
		for _, cs := range m.clusters {
			if cs.id == id {
				cs.members = count
				found = true
				break
			}
		}
		if !found {
			c := centroids[id]
			if c == nil {
				c = make([]float32, 1)
			}
			m.clusters = append(m.clusters, &clusterState{
				id: id, centroid: c, dataType: dataType, members: count,
			})
			if id >= m.nextID {
				m.nextID = id + 1
			}
		}
	}
	total := 0
	for _, cs := range m.clusters {
		total += cs.members
	}
	m.total = total
}

// --- vector helpers ---

func cosineDist(a, b []float32) float64 {
	var dot float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
	}
	return 1 - dot // assumes both L2-normalized
}

func normalizeCopy(v []float32) []float32 {
	out := append([]float32(nil), v...)
	normalizeInPlace(out)
	return out
}

func normalizeInPlace(v []float32) {
	var s float64
	for _, x := range v {
		s += float64(x) * float64(x)
	}
	if s == 0 {
		return
	}
	inv := float32(1.0 / math.Sqrt(s))
	for i := range v {
		v[i] *= inv
	}
}
