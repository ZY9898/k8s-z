package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"k8s-z/internal/model"
)

// ListOptions controls a resource list.
type ListOptions struct {
	Namespace     string
	AllNamespaces bool
	LabelSelector string
	FieldSelector string
	Limit         int64
	Continue      string
}

// List asks the API server for a table, the same representation kubectl
// uses, so every resource (including CRDs with printer columns) has
// server-defined columns and objects.
func (c *Cluster) List(ctx context.Context, rt model.ResourceType, opts ListOptions) (*model.ResourceList, error) {
	if opts.Limit <= 0 {
		opts.Limit = 500
	}
	ns := opts.Namespace
	if ns == "" {
		ns = c.Profile.Namespace
	}
	if ns == "" {
		ns = "default"
	}
	if !rt.Namespaced || opts.AllNamespaces {
		ns = ""
	}
	path := apiPath(rt, ns)
	q := url.Values{}
	q.Set("limit", fmt.Sprint(opts.Limit))
	if opts.Continue != "" {
		q.Set("continue", opts.Continue)
	}
	if opts.LabelSelector != "" {
		q.Set("labelSelector", opts.LabelSelector)
	}
	if opts.FieldSelector != "" {
		q.Set("fieldSelector", opts.FieldSelector)
	}
	q.Set("includeObject", "Object")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.Config.Host, "/")+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, FriendlyError(err)
	}
	req.Header.Set("Accept", "application/json;as=Table;v=v1;g=meta.k8s.io")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, FriendlyError(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, FriendlyError(err)
	}
	if resp.StatusCode == http.StatusNotAcceptable || resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusUnsupportedMediaType {
		return c.listFallback(ctx, rt, opts, ns)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, FriendlyError(statusError(resp.StatusCode, body))
	}
	var table metav1.Table
	if err := json.Unmarshal(body, &table); err != nil {
		return c.listFallback(ctx, rt, opts, ns)
	}
	return tableToList(rt, &table, opts), nil
}

func apiPath(rt model.ResourceType, namespace string) string {
	base := "/apis/" + rt.Group + "/" + rt.Version
	if rt.Group == "" {
		base = "/api/" + rt.Version
	}
	if rt.Namespaced && namespace != "" {
		base += "/namespaces/" + url.PathEscape(namespace)
	}
	return base + "/" + url.PathEscape(rt.Resource)
}

func tableToList(rt model.ResourceType, table *metav1.Table, opts ListOptions) *model.ResourceList {
	out := &model.ResourceList{
		Type:            rt,
		Continue:        table.Continue,
		ResourceVersion: table.ResourceVersion,
	}
	statusCol := -1
	readyCol := -1
	for i, def := range table.ColumnDefinitions {
		col := model.Column{
			ID:       columnID(def.Name),
			Title:    def.Name,
			Priority: def.Priority,
			Sortable: true,
			Width:    columnWidth(def.Name),
			Align:    "start",
			Kind:     columnKind(def),
		}
		if col.Kind == "status" && statusCol < 0 {
			statusCol = i
		}
		if col.Kind == "ready" && readyCol < 0 {
			readyCol = i
		}
		out.Columns = append(out.Columns, col)
	}
	if len(out.Columns) == 0 {
		out.Columns = []model.Column{
			{ID: "name", Title: "Name", Width: 260, Sortable: true, Kind: "name"},
			{ID: "age", Title: "Age", Width: 90, Sortable: true, Kind: "age"},
		}
	}
	for _, tr := range table.Rows {
		row := model.Row{Cells: make([]string, len(out.Columns))}
		for i := range out.Columns {
			if i < len(tr.Cells) {
				row.Cells[i] = cellString(tr.Cells[i])
			}
		}
		var obj unstructured.Unstructured
		if len(tr.Object.Raw) > 0 {
			_ = json.Unmarshal(tr.Object.Raw, &obj.Object)
		}
		row.Name = obj.GetName()
		row.Namespace = obj.GetNamespace()
		row.UID = string(obj.GetUID())
		row.CreatedAt = obj.GetCreationTimestamp().Time
		row.Object = append(json.RawMessage(nil), tr.Object.Raw...)
		if row.Name == "" && len(row.Cells) > 0 {
			row.Name = row.Cells[0]
		}
		if row.UID == "" {
			row.UID = row.Namespace + "/" + row.Name
		}
		if statusCol >= 0 && statusCol < len(row.Cells) {
			row.Status = row.Cells[statusCol]
		} else if readyCol >= 0 && readyCol < len(row.Cells) {
			row.Status = row.Cells[readyCol]
		}
		row.Tone = statusTone(rt.Kind, row.Status, row.Cells)
		out.Rows = append(out.Rows, row)
	}
	return out
}

func columnID(name string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(name), " ", "-"))
}

func columnWidth(name string) float32 {
	switch strings.ToLower(name) {
	case "name":
		return 280
	case "namespace":
		return 150
	case "status", "ready":
		return 150
	case "age":
		return 90
	case "restarts":
		return 90
	case "keys":
		return 110
	default:
		return 140
	}
}

func columnKind(def metav1.TableColumnDefinition) string {
	n := strings.ToLower(def.Name)
	switch n {
	case "name":
		return "name"
	case "namespace":
		return "namespace"
	case "age":
		return "age"
	case "ready":
		return "ready"
	case "status", "state":
		return "status"
	}
	if def.Format == "name" {
		return "name"
	}
	if def.Format == "date" {
		return "age"
	}
	return "text"
}

func cellString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		if x == float64(int64(x)) {
			return fmt.Sprintf("%d", int64(x))
		}
		return fmt.Sprintf("%v", x)
	case json.Number:
		return x.String()
	default:
		b, err := json.Marshal(x)
		if err == nil {
			return string(b)
		}
		return fmt.Sprint(x)
	}
}

func statusTone(kind, status string, cells []string) string {
	s := strings.ToLower(status)
	if s == "" {
		for _, c := range cells {
			lc := strings.ToLower(c)
			if strings.Contains(lc, "crashloop") || strings.Contains(lc, "error") || strings.Contains(lc, "failed") || strings.Contains(lc, "notready") || strings.Contains(lc, "evicted") {
				return "danger"
			}
		}
		return "muted"
	}
	switch {
	case strings.Contains(s, "crashloop"), strings.Contains(s, "error"), strings.Contains(s, "failed"),
		strings.Contains(s, "notready"), strings.Contains(s, "evicted"), strings.Contains(s, "unknown"),
		strings.Contains(s, "imagepull"), strings.Contains(s, "errimagepull"), strings.Contains(s, "backoff"):
		return "danger"
	case strings.Contains(s, "pending"), strings.Contains(s, "terminating"), strings.Contains(s, "containercreating"),
		strings.Contains(s, "init:"), strings.Contains(s, "podinitializing"), strings.Contains(s, "not ready"),
		strings.Contains(s, "unavailable"):
		return "warning"
	case strings.Contains(s, "running"), strings.Contains(s, "active"), strings.Contains(s, "ready"),
		strings.Contains(s, "completed"), strings.Contains(s, "succeeded"), strings.Contains(s, "bound"),
		strings.Contains(s, "available"):
		return "success"
	}
	// Ready columns are often "2/3": not ready is a warning.
	if strings.Contains(status, "/") {
		parts := strings.SplitN(status, "/", 2)
		if len(parts) == 2 && parts[0] != parts[1] {
			return "warning"
		}
		return "success"
	}
	return "muted"
}

func statusError(code int, body []byte) error {
	var st metav1.Status
	detail := strings.TrimSpace(string(body))
	if err := json.Unmarshal(body, &st); err == nil {
		if st.Message != "" {
			detail = st.Message
		}
	}
	if len(detail) > 500 {
		detail = detail[:500]
	}
	switch code {
	case http.StatusUnauthorized:
		return &Error{Message: "凭据无效或已过期，请重新导入 kubeconfig", Detail: detail, Code: int32(code)}
	case http.StatusForbidden:
		return &Error{Message: "当前账号没有权限读取该资源", Detail: detail, Code: int32(code)}
	case http.StatusNotFound:
		return &Error{Message: "资源不存在或 API 路径不可用", Detail: detail, Code: int32(code)}
	case http.StatusConflict:
		return &Error{Message: "资源已被其他人修改，请刷新后重试", Detail: detail, Code: int32(code)}
	case http.StatusUnprocessableEntity:
		return &Error{Message: "配置未通过服务端校验", Detail: detail, Code: int32(code)}
	case http.StatusTooManyRequests:
		return &Error{Message: "API Server 请求过于频繁，请稍后重试", Detail: detail, Code: int32(code)}
	}
	if detail == "" {
		detail = fmt.Sprintf("API Server 返回 HTTP %d", code)
	}
	return &Error{Message: fmt.Sprintf("API Server 返回 HTTP %d", code), Detail: detail, Code: int32(code)}
}

func (c *Cluster) listFallback(ctx context.Context, rt model.ResourceType, opts ListOptions, ns string) (*model.ResourceList, error) {
	if opts.Limit <= 0 {
		opts.Limit = 500
	}
	lo := metav1.ListOptions{
		Limit:         opts.Limit,
		Continue:      opts.Continue,
		LabelSelector: opts.LabelSelector,
		FieldSelector: opts.FieldSelector,
	}
	var list *unstructured.UnstructuredList
	var err error
	if rt.Namespaced {
		if ns == "" {
			list, err = c.Dynamic.Resource(GVR(rt)).List(ctx, lo)
		} else {
			list, err = c.Dynamic.Resource(GVR(rt)).Namespace(ns).List(ctx, lo)
		}
	} else {
		list, err = c.Dynamic.Resource(GVR(rt)).List(ctx, lo)
	}
	if err != nil {
		return nil, FriendlyError(err)
	}
	out := &model.ResourceList{
		Type:            rt,
		Continue:        list.GetContinue(),
		ResourceVersion: list.GetResourceVersion(),
		Warning:         "服务端未返回 Table，已使用通用列",
	}
	includeNS := rt.Namespaced && ns == ""
	if includeNS {
		out.Columns = append(out.Columns, model.Column{ID: "namespace", Title: "Namespace", Width: 150, Sortable: true, Kind: "namespace"})
	}
	out.Columns = append(out.Columns, model.Column{ID: "name", Title: "Name", Width: 280, Sortable: true, Kind: "name"})
	out.Columns = append(out.Columns, model.Column{ID: "status", Title: "Status", Width: 150, Sortable: true, Kind: "status"})
	out.Columns = append(out.Columns, model.Column{ID: "age", Title: "Age", Width: 90, Sortable: true, Kind: "age"})
	for i := range list.Items {
		obj := &list.Items[i]
		row := model.Row{
			Name:      obj.GetName(),
			Namespace: obj.GetNamespace(),
			UID:       string(obj.GetUID()),
			CreatedAt: obj.GetCreationTimestamp().Time,
		}
		if row.UID == "" {
			row.UID = row.Namespace + "/" + row.Name
		}
		status := objectStatus(obj)
		row.Status = status
		row.Tone = statusTone(rt.Kind, status, nil)
		if includeNS {
			row.Cells = append(row.Cells, row.Namespace)
		}
		row.Cells = append(row.Cells, row.Name, status, ageString(row.CreatedAt))
		raw, _ := json.Marshal(obj.Object)
		row.Object = raw
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

func objectStatus(obj *unstructured.Unstructured) string {
	if v, ok, _ := unstructured.NestedString(obj.Object, "status", "phase"); ok {
		return v
	}
	if conds, ok, _ := unstructured.NestedSlice(obj.Object, "status", "conditions"); ok {
		for _, c := range conds {
			m, _ := c.(map[string]any)
			if m == nil {
				continue
			}
			typ, _ := m["type"].(string)
			st, _ := m["status"].(string)
			if typ == "Ready" || typ == "Available" {
				return typ + "=" + st
			}
		}
	}
	if replicas, ok, _ := unstructured.NestedInt64(obj.Object, "status", "replicas"); ok {
		available, _, _ := unstructured.NestedInt64(obj.Object, "status", "availableReplicas")
		return fmt.Sprintf("%d/%d", available, replicas)
	}
	return ""
}

func ageString(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// ResourceRefFromRow rebuilds a schema GVR for a row.
func ResourceRefFromRow(rt model.ResourceType, row model.Row) schema.GroupVersionResource {
	return GVR(rt)
}
