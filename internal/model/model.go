// Package model holds the data shared by the Kubernetes client and the
// native UI. The types are plain values: the client fills them off the UI
// thread, and the view reads copies of them.
package model

import (
	"encoding/json"
	"time"
)

// Profile is an imported kubeconfig context, without credentials. The
// kubeconfig itself stays in the app's user data directory.
type Profile struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Context    string    `json:"context"`
	Cluster    string    `json:"cluster"`
	User       string    `json:"user"`
	Server     string    `json:"server"`
	Namespace  string    `json:"namespace"`
	File       string    `json:"file"`
	AuthType   string    `json:"authType"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt"`
}

// ConnectionStatus is what the app knows about a cluster connection.
type ConnectionStatus struct {
	State     string    `json:"state"` // unknown, connecting, ok, error
	Version   string    `json:"version"`
	LatencyMS int64     `json:"latencyMs"`
	Error     string    `json:"error"`
	CheckedAt time.Time `json:"checkedAt"`
}

// ClusterInfo is a profile with its latest connection status.
type ClusterInfo struct {
	Profile
	Status ConnectionStatus `json:"status"`
}

// ContextInfo describes one context of a kubeconfig file before import.
type ContextInfo struct {
	Context   string   `json:"context"`
	Cluster   string   `json:"cluster"`
	User      string   `json:"user"`
	Server    string   `json:"server"`
	Namespace string   `json:"namespace"`
	AuthType  string   `json:"authType"`
	Current   bool     `json:"current"`
	Warnings  []string `json:"warnings"`
}

// ResourceType is one API resource the cluster serves.
type ResourceType struct {
	Group       string   `json:"group"`
	Version     string   `json:"version"`
	Resource    string   `json:"resource"`
	Kind        string   `json:"kind"`
	Verbs       []string `json:"verbs"`
	ShortNames  []string `json:"shortNames"`
	Categories  []string `json:"categories"`
	Namespaced  bool     `json:"namespaced"`
	Preferred   bool     `json:"preferred"`
	APIVersion  string   `json:"apiVersion"`
	GroupPretty string   `json:"groupPretty"`
}

// GVR returns the resource's group, version and name.
func (r ResourceType) GVR() (group, version, resource string) {
	return r.Group, r.Version, r.Resource
}

// Can reports whether the resource supports a verb.
func (r ResourceType) Can(verb string) bool {
	for _, v := range r.Verbs {
		if v == verb {
			return true
		}
	}
	return false
}

// Column is one column of a resource table.
type Column struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Width    float32 `json:"width"`
	Sortable bool    `json:"sortable"`
	Priority int32   `json:"priority"`
	Align    string  `json:"align"` // start, center, end
	Kind     string  `json:"kind"`  // name, namespace, status, age, text
}

// Row is one row of a resource table.
type Row struct {
	UID       string          `json:"uid"`
	Name      string          `json:"name"`
	Namespace string          `json:"namespace"`
	CreatedAt time.Time       `json:"createdAt"`
	Cells     []string        `json:"cells"`
	Status    string          `json:"status"`
	Tone      string          `json:"tone"`     // success, warning, danger, info, muted
	CPU       int64           `json:"cpu"`      // nanocores, Pod table only
	Memory    int64           `json:"memory"`   // bytes, Pod table only
	HasUsage  bool            `json:"hasUsage"` // metrics-server returned this pod
	Object    json.RawMessage `json:"object,omitempty"`
}

// ResourceList is a page of a resource table.
type ResourceList struct {
	Type            ResourceType `json:"type"`
	Columns         []Column     `json:"columns"`
	Rows            []Row        `json:"rows"`
	Continue        string       `json:"continue"`
	ResourceVersion string       `json:"resourceVersion"`
	Warning         string       `json:"warning"`
}

// Event is a Kubernetes event as the UI shows it.
type Event struct {
	Type      string    `json:"type"`
	Reason    string    `json:"reason"`
	Message   string    `json:"message"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	Namespace string    `json:"namespace"`
	Component string    `json:"component"`
	Count     int32     `json:"count"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
}

// Condition is a status condition of a resource.
type Condition struct {
	Type    string    `json:"type"`
	Status  string    `json:"status"`
	Reason  string    `json:"reason"`
	Message string    `json:"message"`
	Time    time.Time `json:"time"`
}

// ResourceSummary is the overview tab of the inspector.
type ResourceSummary struct {
	APIVersion  string            `json:"apiVersion"`
	Kind        string            `json:"kind"`
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	UID         string            `json:"uid"`
	CreatedAt   time.Time         `json:"createdAt"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	Owner       []OwnerRef        `json:"owner"`
	Conditions  []Condition       `json:"conditions"`
	Fields      []Field           `json:"fields"`
	Containers  []Container       `json:"containers"`
	SecretData  map[string]string `json:"secretData,omitempty"`
	YAML        string            `json:"yaml"`
}

// OwnerRef names a resource that owns another.
type OwnerRef struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	UID        string `json:"uid"`
}

// Field is a labelled value in the inspector.
type Field struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Mono  bool   `json:"mono"`
}

// Container describes one container of a pod.
type Container struct {
	Name     string `json:"name"`
	Image    string `json:"image"`
	Ready    bool   `json:"ready"`
	Restarts int32  `json:"restarts"`
	State    string `json:"state"`
	Reason   string `json:"reason"`
	Init     bool   `json:"init"`
}

// RelatedGroup is a list of related resources shown in the inspector.
type RelatedGroup struct {
	Title string       `json:"title"`
	Type  ResourceType `json:"type"`
	Rows  []Row        `json:"rows"`
	Error string       `json:"error"`
}

// PodUsage is the current usage of one pod.
type PodUsage struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	CPU       int64  `json:"cpu"`    // nanocores
	Memory    int64  `json:"memory"` // bytes
}

// ClusterMetrics is the current usage of a cluster.
type ClusterMetrics struct {
	Available      bool   `json:"available"`
	Message        string `json:"message"`
	CPUUsage       int64  `json:"cpuUsage"`       // nanocores
	CPUCapacity    int64  `json:"cpuCapacity"`    // nanocores
	MemoryUsage    int64  `json:"memoryUsage"`    // bytes
	MemoryCapacity int64  `json:"memoryCapacity"` // bytes
	PodUsage       int64  `json:"podUsage"`
	PodCapacity    int64  `json:"podCapacity"`
	Nodes          int    `json:"nodes"`
	NodesReady     int    `json:"nodesReady"`
	Pods           int    `json:"pods"`
	Namespaces     int    `json:"namespaces"`
}

// NodeMetric is one node's usage.
type NodeMetric struct {
	Name        string `json:"name"`
	CPUUsage    int64  `json:"cpuUsage"`
	MemoryUsage int64  `json:"memoryUsage"`
}

// ApplyOptions controls YAML apply.
type ApplyOptions struct {
	DefaultNamespace string
	DryRun           bool
	Force            bool
	CreateOnly       bool
}

// ApplyResult is the outcome of one YAML document.
type ApplyResult struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
	Action     string `json:"action"` // created, configured, unchanged, validated
}

// LogOptions selects a log stream.
type LogOptions struct {
	Container    string
	Previous     bool
	Follow       bool
	Timestamps   bool
	TailLines    int64
	SinceSeconds int64
}

// PortForwardOptions starts a port forward.
type PortForwardOptions struct {
	Namespace  string
	Pod        string
	Service    string
	RemotePort int
	LocalPort  int // 0 chooses a free port
	Address    string
}

// PortForward is an active forward.
type PortForward struct {
	ID         string    `json:"id"`
	ClusterID  string    `json:"clusterId"`
	Namespace  string    `json:"namespace"`
	Pod        string    `json:"pod"`
	Service    string    `json:"service"`
	LocalPort  int       `json:"localPort"`
	RemotePort int       `json:"remotePort"`
	State      string    `json:"state"` // starting, active, error, stopped
	Error      string    `json:"error"`
	StartedAt  time.Time `json:"startedAt"`
}

// DeleteOptions controls a resource deletion.
type DeleteOptions struct {
	Propagation string // Background, Foreground, Orphan
	GracePeriod *int64
	Force       bool
}

// ExecOptions selects an exec session.
type ExecOptions struct {
	Container string
	Command   []string
}

// ResourceRef identifies one object.
type ResourceRef struct {
	Type      ResourceType
	Namespace string
	Name      string
}
