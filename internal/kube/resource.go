package kube

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"

	"k8s-z/internal/model"
)

// Get fetches one object.
func (c *Cluster) Get(ctx context.Context, rt model.ResourceType, namespace, name string) (*unstructured.Unstructured, error) {
	var obj *unstructured.Unstructured
	var err error
	if rt.Namespaced {
		obj, err = c.Dynamic.Resource(GVR(rt)).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	} else {
		obj, err = c.Dynamic.Resource(GVR(rt)).Get(ctx, name, metav1.GetOptions{})
	}
	if err != nil {
		return nil, FriendlyError(err)
	}
	return obj, nil
}

// GetYAML returns an object as YAML.
func (c *Cluster) GetYAML(ctx context.Context, rt model.ResourceType, namespace, name string) (string, error) {
	obj, err := c.Get(ctx, rt, namespace, name)
	if err != nil {
		return "", err
	}
	data, err := yaml.Marshal(obj.Object)
	if err != nil {
		return "", FriendlyError(err)
	}
	return string(data), nil
}

// Summary builds the overview tab.
func (c *Cluster) Summary(ctx context.Context, rt model.ResourceType, namespace, name string) (*model.ResourceSummary, error) {
	obj, err := c.Get(ctx, rt, namespace, name)
	if err != nil {
		return nil, err
	}
	data, _ := yaml.Marshal(obj.Object)
	s := &model.ResourceSummary{
		APIVersion:  obj.GetAPIVersion(),
		Kind:        obj.GetKind(),
		Name:        obj.GetName(),
		Namespace:   obj.GetNamespace(),
		UID:         string(obj.GetUID()),
		CreatedAt:   obj.GetCreationTimestamp().Time,
		Labels:      obj.GetLabels(),
		Annotations: obj.GetAnnotations(),
		YAML:        string(data),
	}
	for _, o := range obj.GetOwnerReferences() {
		s.Owner = append(s.Owner, model.OwnerRef{APIVersion: o.APIVersion, Kind: o.Kind, Name: o.Name, UID: string(o.UID)})
	}
	s.Conditions = conditionsOf(obj)
	s.Containers = containersOf(obj)
	s.Fields = fieldsOf(obj, rt.Kind)
	if rt.Kind == "Secret" {
		s.SecretData = map[string]string{}
		if data, ok, _ := unstructured.NestedStringMap(obj.Object, "data"); ok {
			for k, v := range data {
				decoded, err := base64.StdEncoding.DecodeString(v)
				if err == nil {
					s.SecretData[k] = string(decoded)
				} else {
					s.SecretData[k] = v
				}
			}
		}
		if data, ok, _ := unstructured.NestedStringMap(obj.Object, "stringData"); ok {
			for k, v := range data {
				s.SecretData[k] = v
			}
		}
	}
	return s, nil
}

func conditionsOf(obj *unstructured.Unstructured) []model.Condition {
	conds, ok, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
	if !ok {
		return nil
	}
	out := make([]model.Condition, 0, len(conds))
	for _, c := range conds {
		m, _ := c.(map[string]any)
		if m == nil {
			continue
		}
		cond := model.Condition{}
		cond.Type, _ = m["type"].(string)
		cond.Status, _ = m["status"].(string)
		cond.Reason, _ = m["reason"].(string)
		cond.Message, _ = m["message"].(string)
		for _, k := range []string{"lastTransitionTime", "lastUpdateTime"} {
			if v, ok := m[k].(string); ok && v != "" {
				if t, err := time.Parse(time.RFC3339, v); err == nil {
					cond.Time = t
					break
				}
			}
		}
		out = append(out, cond)
	}
	return out
}

func containersOf(obj *unstructured.Unstructured) []model.Container {
	var out []model.Container
	statuses := map[string]map[string]any{}
	if arr, ok, _ := unstructured.NestedSlice(obj.Object, "status", "containerStatuses"); ok {
		for _, a := range arr {
			m, _ := a.(map[string]any)
			if m == nil {
				continue
			}
			name, _ := m["name"].(string)
			statuses[name] = m
		}
	}
	if arr, ok, _ := unstructured.NestedSlice(obj.Object, "status", "initContainerStatuses"); ok {
		for _, a := range arr {
			m, _ := a.(map[string]any)
			if m == nil {
				continue
			}
			name, _ := m["name"].(string)
			statuses[name] = m
		}
	}
	add := func(list []any, init bool) {
		for _, a := range list {
			m, _ := a.(map[string]any)
			if m == nil {
				continue
			}
			ct := model.Container{Init: init}
			ct.Name, _ = m["name"].(string)
			ct.Image, _ = m["image"].(string)
			if st := statuses[ct.Name]; st != nil {
				ct.Ready, _ = st["ready"].(bool)
				if r, ok := st["restartCount"].(int64); ok {
					ct.Restarts = int32(r)
				}
				state, _ := st["state"].(map[string]any)
				for k := range state {
					ct.State = k
					if detail, ok := state[k].(map[string]any); ok {
						ct.Reason, _ = detail["reason"].(string)
					}
					break
				}
			}
			out = append(out, ct)
		}
	}
	if arr, ok, _ := unstructured.NestedSlice(obj.Object, "spec", "initContainers"); ok {
		add(arr, true)
	}
	if arr, ok, _ := unstructured.NestedSlice(obj.Object, "spec", "containers"); ok {
		add(arr, false)
	}
	return out
}

func fieldsOf(obj *unstructured.Unstructured, kind string) []model.Field {
	var out []model.Field
	add := func(label, value string) {
		if value != "" {
			out = append(out, model.Field{Label: label, Value: value})
		}
	}
	addMono := func(label, value string) {
		if value != "" {
			out = append(out, model.Field{Label: label, Value: value, Mono: true})
		}
	}
	switch kind {
	case "Pod":
		add("节点", nestedString(obj, "spec", "nodeName"))
		add("Pod IP", nestedString(obj, "status", "podIP"))
		add("服务账号", nestedString(obj, "spec", "serviceAccountName"))
		add("QoS", nestedString(obj, "status", "qosClass"))
		add("重启策略", nestedString(obj, "spec", "restartPolicy"))
		addMono("控制器", ownerLabel(obj))
	case "Deployment", "StatefulSet", "ReplicaSet":
		add("副本", fmt.Sprintf("%v / %v", nestedInt(obj, "status", "readyReplicas"), nestedInt(obj, "spec", "replicas")))
		add("已更新", fmt.Sprint(nestedInt(obj, "status", "updatedReplicas")))
		add("可用", fmt.Sprint(nestedInt(obj, "status", "availableReplicas")))
		add("策略", nestedString(obj, "spec", "strategy", "type"))
	case "DaemonSet":
		add("期望", fmt.Sprint(nestedInt(obj, "status", "desiredNumberScheduled")))
		add("就绪", fmt.Sprint(nestedInt(obj, "status", "numberReady")))
		add("可用", fmt.Sprint(nestedInt(obj, "status", "numberAvailable")))
	case "Service":
		add("类型", nestedString(obj, "spec", "type"))
		addMono("ClusterIP", nestedString(obj, "spec", "clusterIP"))
		addMono("External IP", strings.Join(nestedStrings(obj, "spec", "externalIPs"), ", "))
		add("端口", servicePorts(obj))
	case "Ingress":
		add("类", nestedString(obj, "spec", "ingressClassName"))
		add("规则", fmt.Sprint(len(nestedSlice(obj, "spec", "rules"))))
	case "Node":
		add("角色", nodeRoles(obj))
		add("版本", nestedString(obj, "status", "nodeInfo", "kubeletVersion"))
		add("操作系统", nestedString(obj, "status", "nodeInfo", "operatingSystem"))
		add("内核", nestedString(obj, "status", "nodeInfo", "kernelVersion"))
		add("运行时", nestedString(obj, "status", "nodeInfo", "containerRuntimeVersion"))
		addMono("内部 IP", nodeAddress(obj, corev1.NodeInternalIP))
		podsUsed := nestedString(obj, "status", "numPods")
		podsCap := nestedString(obj, "status", "capacity", "pods")
		if podsCap != "" {
			add("Pod 数", podsUsed+" / "+podsCap)
		}
		add("可调度", boolText(!nestedBool(obj, "spec", "unschedulable")))
	case "Job":
		add("完成", fmt.Sprintf("%v / %v", nestedInt(obj, "status", "succeeded"), nestedInt(obj, "spec", "completions")))
		add("并行", fmt.Sprint(nestedInt(obj, "spec", "parallelism")))
	case "CronJob":
		add("调度", nestedString(obj, "spec", "schedule"))
		add("暂停", boolText(nestedBool(obj, "spec", "suspend")))
		add("最近调度", nestedString(obj, "status", "lastScheduleTime"))
	case "PersistentVolumeClaim":
		add("状态", nestedString(obj, "status", "phase"))
		addMono("容量", nestedString(obj, "status", "capacity", "storage"))
		add("访问模式", strings.Join(nestedStrings(obj, "spec", "accessModes"), ", "))
		addMono("StorageClass", nestedString(obj, "spec", "storageClassName"))
	case "PersistentVolume":
		add("状态", nestedString(obj, "status", "phase"))
		addMono("容量", nestedString(obj, "spec", "capacity", "storage"))
		add("回收策略", nestedString(obj, "spec", "persistentVolumeReclaimPolicy"))
		addMono("StorageClass", nestedString(obj, "spec", "storageClassName"))
	case "Namespace":
		add("状态", nestedString(obj, "status", "phase"))
	case "CustomResourceDefinition":
		add("组", nestedString(obj, "spec", "group"))
		add("范围", nestedString(obj, "spec", "scope"))
		add("Kind", nestedString(obj, "spec", "names", "kind"))
	}
	return out
}

func nestedString(obj *unstructured.Unstructured, fields ...string) string {
	v, _, _ := unstructured.NestedString(obj.Object, fields...)
	return v
}

func nestedBool(obj *unstructured.Unstructured, fields ...string) bool {
	v, _, _ := unstructured.NestedBool(obj.Object, fields...)
	return v
}

func nestedInt(obj *unstructured.Unstructured, fields ...string) int64 {
	v, _, _ := unstructured.NestedInt64(obj.Object, fields...)
	return v
}

func nestedSlice(obj *unstructured.Unstructured, fields ...string) []any {
	v, _, _ := unstructured.NestedSlice(obj.Object, fields...)
	return v
}

func nestedStrings(obj *unstructured.Unstructured, fields ...string) []string {
	v, _, _ := unstructured.NestedStringSlice(obj.Object, fields...)
	return v
}

func boolText(v bool) string {
	if v {
		return "是"
	}
	return "否"
}

func ownerLabel(obj *unstructured.Unstructured) string {
	refs := obj.GetOwnerReferences()
	if len(refs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(refs))
	for _, r := range refs {
		parts = append(parts, r.Kind+"/"+r.Name)
	}
	return strings.Join(parts, ", ")
}

func servicePorts(obj *unstructured.Unstructured) string {
	arr := nestedSlice(obj, "spec", "ports")
	parts := make([]string, 0, len(arr))
	for _, p := range arr {
		m, _ := p.(map[string]any)
		if m == nil {
			continue
		}
		port, _ := m["port"].(int64)
		proto, _ := m["protocol"].(string)
		target, _ := m["targetPort"]
		parts = append(parts, fmt.Sprintf("%d/%s → %v", port, proto, target))
	}
	return strings.Join(parts, ", ")
}

func nodeRoles(obj *unstructured.Unstructured) string {
	labels := obj.GetLabels()
	var roles []string
	for k, v := range labels {
		if strings.HasPrefix(k, "node-role.kubernetes.io/") {
			role := strings.TrimPrefix(k, "node-role.kubernetes.io/")
			if role == "" {
				role = v
			}
			roles = append(roles, role)
		}
	}
	sort.Strings(roles)
	if len(roles) == 0 {
		return "<none>"
	}
	return strings.Join(roles, ", ")
}

func nodeAddress(obj *unstructured.Unstructured, typ corev1.NodeAddressType) string {
	arr := nestedSlice(obj, "status", "addresses")
	for _, a := range arr {
		m, _ := a.(map[string]any)
		if m == nil {
			continue
		}
		if t, _ := m["type"].(string); t == string(typ) {
			v, _ := m["address"].(string)
			return v
		}
	}
	return ""
}

// ParseYAML decodes a multi-document YAML or JSON stream.
func ParseYAML(data string) ([]*unstructured.Unstructured, error) {
	dec := utilyaml.NewYAMLOrJSONDecoder(strings.NewReader(data), 4096)
	var out []*unstructured.Unstructured
	for {
		obj := &unstructured.Unstructured{}
		err := dec.Decode(obj)
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, FriendlyError(fmt.Errorf("解析 YAML: %w", err))
		}
		if len(obj.Object) == 0 {
			continue
		}
		out = append(out, obj)
	}
	if len(out) == 0 {
		return nil, &Error{Message: "YAML 中没有可应用的资源"}
	}
	return out, nil
}

// Apply creates or updates resources from a multi-document YAML. It uses
// server-side apply so editable fields keep their other managers.
func (c *Cluster) Apply(ctx context.Context, data string, opts model.ApplyOptions) ([]model.ApplyResult, error) {
	docs, err := ParseYAML(data)
	if err != nil {
		return nil, err
	}
	results := make([]model.ApplyResult, 0, len(docs))
	for i, obj := range docs {
		res, err := c.applyOne(ctx, obj, opts)
		if err != nil {
			return results, FriendlyError(fmt.Errorf("第 %d 个资源: %w", i+1, err))
		}
		results = append(results, res)
	}
	return results, nil
}

func (c *Cluster) applyOne(ctx context.Context, obj *unstructured.Unstructured, opts model.ApplyOptions) (model.ApplyResult, error) {
	gvk := obj.GroupVersionKind()
	if gvk.Kind == "" || gvk.Version == "" {
		return model.ApplyResult{}, fmt.Errorf("缺少 apiVersion 或 kind")
	}
	mapping, err := c.RESTMapping(ctx, gvk)
	if err != nil {
		return model.ApplyResult{}, err
	}
	ns := obj.GetNamespace()
	if mapping.Scope.Name() == "namespace" {
		if ns == "" {
			ns = opts.DefaultNamespace
			if ns == "" {
				ns = c.Profile.Namespace
			}
			if ns == "" {
				ns = "default"
			}
			obj.SetNamespace(ns)
		}
	} else {
		obj.SetNamespace("")
		ns = ""
	}
	name := obj.GetName()
	if name == "" {
		return model.ApplyResult{}, fmt.Errorf("缺少 metadata.name；暂不支持 generateName")
	}
	data, err := json.Marshal(obj.Object)
	if err != nil {
		return model.ApplyResult{}, err
	}
	res := model.ApplyResult{APIVersion: gvk.GroupVersion().String(), Kind: gvk.Kind, Namespace: ns, Name: name}
	dryRun := []string(nil)
	if opts.DryRun {
		dryRun = []string{metav1.DryRunAll}
	}
	if opts.CreateOnly {
		var created *unstructured.Unstructured
		if mapping.Scope.Name() == "namespace" {
			created, err = c.Dynamic.Resource(mapping.Resource).Namespace(ns).Create(ctx, obj, metav1.CreateOptions{DryRun: dryRun})
		} else {
			created, err = c.Dynamic.Resource(mapping.Resource).Create(ctx, obj, metav1.CreateOptions{DryRun: dryRun})
		}
		if err != nil {
			return res, err
		}
		if opts.DryRun {
			res.Action = "validated"
		} else {
			res.Action = "created"
			_ = created
		}
		return res, nil
	}
	patchOpts := metav1.PatchOptions{FieldManager: "k8s-z", Force: &opts.Force, DryRun: dryRun}
	var out *unstructured.Unstructured
	if mapping.Scope.Name() == "namespace" {
		out, err = c.Dynamic.Resource(mapping.Resource).Namespace(ns).Patch(ctx, name, types.ApplyPatchType, data, patchOpts)
	} else {
		out, err = c.Dynamic.Resource(mapping.Resource).Patch(ctx, name, types.ApplyPatchType, data, patchOpts)
	}
	if err != nil {
		// Some older or aggregated APIs do not support server-side apply.
		if apierrors.IsUnsupportedMediaType(err) || apierrors.IsNotFound(err) {
			out, err = c.applyFallback(ctx, mapping, obj, ns, name, opts)
		}
	}
	if err != nil {
		return res, err
	}
	if opts.DryRun {
		res.Action = "validated"
	} else if out != nil && out.GetResourceVersion() != "" {
		res.Action = "configured"
	} else {
		res.Action = "configured"
	}
	return res, nil
}

func (c *Cluster) applyFallback(ctx context.Context, mapping *meta.RESTMapping, obj *unstructured.Unstructured, ns, name string, opts model.ApplyOptions) (*unstructured.Unstructured, error) {
	var current *unstructured.Unstructured
	var err error
	if mapping.Scope.Name() == "namespace" {
		current, err = c.Dynamic.Resource(mapping.Resource).Namespace(ns).Get(ctx, name, metav1.GetOptions{})
	} else {
		current, err = c.Dynamic.Resource(mapping.Resource).Get(ctx, name, metav1.GetOptions{})
	}
	if apierrors.IsNotFound(err) {
		if mapping.Scope.Name() == "namespace" {
			return c.Dynamic.Resource(mapping.Resource).Namespace(ns).Create(ctx, obj, metav1.CreateOptions{})
		}
		return c.Dynamic.Resource(mapping.Resource).Create(ctx, obj, metav1.CreateOptions{})
	}
	if err != nil {
		return nil, err
	}
	obj.SetResourceVersion(current.GetResourceVersion())
	if mapping.Scope.Name() == "namespace" {
		return c.Dynamic.Resource(mapping.Resource).Namespace(ns).Update(ctx, obj, metav1.UpdateOptions{})
	}
	return c.Dynamic.Resource(mapping.Resource).Update(ctx, obj, metav1.UpdateOptions{})
}

// Delete removes an object.
func (c *Cluster) Delete(ctx context.Context, rt model.ResourceType, namespace, name string, opts model.DeleteOptions) error {
	policy := metav1.DeletePropagationBackground
	switch opts.Propagation {
	case "Foreground":
		policy = metav1.DeletePropagationForeground
	case "Orphan":
		policy = metav1.DeletePropagationOrphan
	}
	dopts := metav1.DeleteOptions{PropagationPolicy: &policy, GracePeriodSeconds: opts.GracePeriod}
	if opts.Force {
		zero := int64(0)
		dopts.GracePeriodSeconds = &zero
	}
	var err error
	if rt.Namespaced {
		err = c.Dynamic.Resource(GVR(rt)).Namespace(namespace).Delete(ctx, name, dopts)
	} else {
		err = c.Dynamic.Resource(GVR(rt)).Delete(ctx, name, dopts)
	}
	if err != nil {
		return FriendlyError(err)
	}
	return nil
}

// Scale sets replicas on a workload.
func (c *Cluster) Scale(ctx context.Context, rt model.ResourceType, namespace, name string, replicas int32) error {
	if replicas < 0 {
		return &Error{Message: "副本数不能为负数"}
	}
	patch := fmt.Sprintf(`{"spec":{"replicas":%d}}`, replicas)
	var err error
	if rt.Namespaced {
		_, err = c.Dynamic.Resource(GVR(rt)).Namespace(namespace).Patch(ctx, name, types.MergePatchType, []byte(patch), metav1.PatchOptions{})
	} else {
		return &Error{Message: "该资源不支持扩缩容"}
	}
	return FriendlyError(err)
}

// Restart triggers a rolling restart by changing the pod template's
// restartedAt annotation.
func (c *Cluster) Restart(ctx context.Context, rt model.ResourceType, namespace, name string) error {
	stamp := time.Now().Format(time.RFC3339)
	patch := fmt.Sprintf(`{"spec":{"template":{"metadata":{"annotations":{"kubectl.kubernetes.io/restartedAt":%q}}}}}`, stamp)
	var err error
	if rt.Namespaced {
		_, err = c.Dynamic.Resource(GVR(rt)).Namespace(namespace).Patch(ctx, name, types.MergePatchType, []byte(patch), metav1.PatchOptions{})
	} else {
		return &Error{Message: "该资源不支持重启"}
	}
	return FriendlyError(err)
}

// EvictPod asks the API server to evict a pod.
func (c *Cluster) EvictPod(ctx context.Context, namespace, name string) error {
	zero := int64(0)
	err := c.Client.PolicyV1().Evictions(namespace).Evict(ctx, &policyv1.Eviction{
		ObjectMeta:    metav1.ObjectMeta{Name: name, Namespace: namespace},
		DeleteOptions: &metav1.DeleteOptions{GracePeriodSeconds: &zero},
	})
	return FriendlyError(err)
}

// Cordon marks a node unschedulable or schedulable.
func (c *Cluster) Cordon(ctx context.Context, name string, unschedulable bool) error {
	patch := fmt.Sprintf(`{"spec":{"unschedulable":%t}}`, unschedulable)
	_, err := c.Client.CoreV1().Nodes().Patch(ctx, name, types.MergePatchType, []byte(patch), metav1.PatchOptions{})
	return FriendlyError(err)
}

// SuspendCronJob pauses or resumes a CronJob.
func (c *Cluster) SuspendCronJob(ctx context.Context, namespace, name string, suspend bool) error {
	patch := fmt.Sprintf(`{"spec":{"suspend":%t}}`, suspend)
	_, err := c.Dynamic.Resource(GVR(model.ResourceType{Group: "batch", Version: "v1", Resource: "cronjobs", Namespaced: true, Kind: "CronJob"})).Namespace(namespace).Patch(ctx, name, types.MergePatchType, []byte(patch), metav1.PatchOptions{})
	return FriendlyError(err)
}

// TriggerCronJob creates a Job from a CronJob's jobTemplate.
func (c *Cluster) TriggerCronJob(ctx context.Context, namespace, name string) (string, error) {
	cj, err := c.Get(ctx, model.ResourceType{Group: "batch", Version: "v1", Resource: "cronjobs", Namespaced: true, Kind: "CronJob"}, namespace, name)
	if err != nil {
		return "", err
	}
	spec, ok, _ := unstructured.NestedMap(cj.Object, "spec", "jobTemplate", "spec")
	if !ok {
		return "", &Error{Message: "CronJob 没有 jobTemplate"}
	}
	jobName := fmt.Sprintf("%s-manual-%d", name, time.Now().Unix())
	job := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "batch/v1",
		"kind":       "Job",
		"metadata": map[string]any{
			"name":      jobName,
			"namespace": namespace,
			"labels":    map[string]any{"k8s-z/triggered-from": name},
		},
		"spec": spec,
	}}
	_, err = c.Dynamic.Resource(GVR(model.ResourceType{Group: "batch", Version: "v1", Resource: "jobs", Namespaced: true, Kind: "Job"})).Namespace(namespace).Create(ctx, job, metav1.CreateOptions{})
	if err != nil {
		return "", FriendlyError(err)
	}
	return jobName, nil
}

// Related returns owner references and common child resources.
func (c *Cluster) Related(ctx context.Context, rt model.ResourceType, namespace, name string) []model.RelatedGroup {
	var out []model.RelatedGroup
	obj, err := c.Get(ctx, rt, namespace, name)
	if err != nil {
		return []model.RelatedGroup{{Title: "关联资源", Error: err.Error()}}
	}
	if refs := obj.GetOwnerReferences(); len(refs) > 0 {
		var rows []model.Row
		for _, o := range refs {
			rows = append(rows, model.Row{Name: o.Name, Namespace: obj.GetNamespace(), UID: string(o.UID), Status: o.Kind, Tone: "info"})
		}
		out = append(out, model.RelatedGroup{Title: "所有者", Rows: rows})
	}
	switch rt.Kind {
	case "Deployment":
		rsType, err := c.ResourceByKind(ctx, "ReplicaSet")
		if err == nil {
			labels := selectorLabels(obj)
			list, err := c.List(ctx, rsType, ListOptions{Namespace: namespace, LabelSelector: labels, Limit: 100})
			group := model.RelatedGroup{Title: "ReplicaSets", Type: rsType}
			if err != nil {
				group.Error = err.Error()
			} else {
				group.Rows = list.Rows
			}
			out = append(out, group)
		}
		podType, err := c.ResourceByKind(ctx, "Pod")
		if err == nil {
			list, err := c.List(ctx, podType, ListOptions{Namespace: namespace, LabelSelector: selectorLabels(obj), Limit: 200})
			group := model.RelatedGroup{Title: "Pods", Type: podType}
			if err != nil {
				group.Error = err.Error()
			} else {
				group.Rows = list.Rows
			}
			out = append(out, group)
		}
	case "StatefulSet", "DaemonSet":
		podType, err := c.ResourceByKind(ctx, "Pod")
		if err == nil {
			list, err := c.List(ctx, podType, ListOptions{Namespace: namespace, LabelSelector: selectorLabels(obj), Limit: 200})
			group := model.RelatedGroup{Title: "Pods", Type: podType}
			if err != nil {
				group.Error = err.Error()
			} else {
				group.Rows = list.Rows
			}
			out = append(out, group)
		}
	case "Service":
		podType, err := c.ResourceByKind(ctx, "Pod")
		if err == nil {
			selector := ""
			if m, ok, _ := unstructured.NestedStringMap(obj.Object, "spec", "selector"); ok {
				var parts []string
				for k, v := range m {
					parts = append(parts, k+"="+v)
				}
				sort.Strings(parts)
				selector = strings.Join(parts, ",")
			}
			if selector != "" {
				list, err := c.List(ctx, podType, ListOptions{Namespace: namespace, LabelSelector: selector, Limit: 200})
				group := model.RelatedGroup{Title: "Pods", Type: podType}
				if err != nil {
					group.Error = err.Error()
				} else {
					group.Rows = list.Rows
				}
				out = append(out, group)
			}
		}
	case "Node":
		podType, err := c.ResourceByKind(ctx, "Pod")
		if err == nil {
			list, err := c.List(ctx, podType, ListOptions{AllNamespaces: true, FieldSelector: "spec.nodeName=" + name, Limit: 300})
			group := model.RelatedGroup{Title: "Pods", Type: podType}
			if err != nil {
				group.Error = err.Error()
			} else {
				group.Rows = list.Rows
			}
			out = append(out, group)
		}
	case "PersistentVolumeClaim":
		pvType, err := c.ResourceByKind(ctx, "PersistentVolume")
		if err == nil {
			list, err := c.List(ctx, pvType, ListOptions{AllNamespaces: true, Limit: 200})
			group := model.RelatedGroup{Title: "PersistentVolumes", Type: pvType}
			if err != nil {
				group.Error = err.Error()
			} else {
				for _, row := range list.Rows {
					var o unstructured.Unstructured
					if len(row.Object) > 0 && json.Unmarshal(row.Object, &o.Object) == nil {
						claim, _, _ := unstructured.NestedString(o.Object, "spec", "claimRef", "name")
						claimNS, _, _ := unstructured.NestedString(o.Object, "spec", "claimRef", "namespace")
						if claim == name && claimNS == namespace {
							group.Rows = append(group.Rows, row)
						}
					}
				}
			}
			out = append(out, group)
		}
	}
	return out
}

func selectorLabels(obj *unstructured.Unstructured) string {
	m, ok, _ := unstructured.NestedStringMap(obj.Object, "spec", "selector", "matchLabels")
	if !ok || len(m) == 0 {
		m, ok, _ = unstructured.NestedStringMap(obj.Object, "spec", "selector")
	}
	if !ok || len(m) == 0 {
		return ""
	}
	parts := make([]string, 0, len(m))
	for k, v := range m {
		parts = append(parts, k+"="+v)
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}
