package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// proxmoxMemoryWarn is the share of memory in use past which the figure is marked. CPU has no
// threshold: it peaks briefly all the time, and a marked CPU would flicker.
const proxmoxMemoryWarn = 90

// proxmox shows a Proxmox VE server, or a whole cluster added up: guests running of all, CPU and
// memory in use. One request, /api2/json/cluster/resources, gives all of it, and a token with
// the PVEAuditor role may read it.
type proxmox struct{ url string }

// proxmoxResource is one entry of cluster/resources; pointers tell a missing field from a zero.
type proxmoxResource struct {
	Type     *string  `json:"type"`
	Status   *string  `json:"status"`
	Template int      `json:"template"` // 1 for a template, which is not a guest that runs
	CPU      *float64 `json:"cpu"`      // share of the node's CPUs in use, 0–1
	MaxCPU   *float64 `json:"maxcpu"`
	Mem      *float64 `json:"mem"`
	MaxMem   *float64 `json:"maxmem"`
}

func (w proxmox) Fetch(ctx context.Context, client *http.Client, secrets map[string]string) ([]Field, error) {
	resources, err := w.resources(ctx, client, secrets)
	if err != nil {
		return nil, err
	}
	running, guests := proxmoxGuests(resources)
	cpu, memory, err := proxmoxUse(resources)
	if err != nil {
		return nil, err
	}
	return []Field{
		{Label: "widget.proxmox.guests", Value: running, Total: guests, Unit: Count},
		{Label: "widget.proxmox.cpu", Value: cpu, Unit: Percent, Bar: true},
		{Label: "widget.proxmox.memory", Value: memory, Unit: Percent, Bar: true,
			Warn: memory >= proxmoxMemoryWarn, WarnWords: "widget.proxmox.memory_warn"},
	}, nil
}

func (proxmox) Placeholder() []Field {
	return []Field{
		{Label: "widget.proxmox.guests", Unit: Count},
		{Label: "widget.proxmox.cpu", Unit: Percent, Bar: true},
		{Label: "widget.proxmox.memory", Unit: Percent, Bar: true},
	}
}

// resources asks Proxmox for every resource of the cluster. Errors name the status, never the token.
func (w proxmox) resources(ctx context.Context, client *http.Client, secrets map[string]string) ([]proxmoxResource, error) {
	url := strings.TrimSuffix(w.url, "/") + "/api2/json/cluster/resources"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("proxmox: %w", err)
	}
	req.Header.Set("Authorization", "PVEAPIToken="+secrets["token_id"]+"="+secrets["token_secret"])
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("proxmox: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("proxmox: %s", res.Status)
	}
	var body struct {
		Data []proxmoxResource `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("proxmox: %w", err)
	}
	return body.Data, nil
}

// proxmoxGuests counts the virtual machines and containers, and those running. A guest on a node
// that is offline still counts, as not running.
func proxmoxGuests(resources []proxmoxResource) (running, all float64) {
	for _, r := range resources {
		if r.Type == nil || (*r.Type != "qemu" && *r.Type != "lxc") || r.Template == 1 {
			continue
		}
		all++
		if r.Status != nil && *r.Status == "running" {
			running++
		}
	}
	return running, all
}

// proxmoxUse adds up the online nodes: CPU in use over all their CPUs, memory in use over all
// their memory, as percentages.
func proxmoxUse(resources []proxmoxResource) (cpu, memory float64, err error) {
	var cpuUsed, cpuAll, memUsed, memAll float64
	for _, r := range resources {
		if r.Type == nil || *r.Type != "node" || r.Status == nil || *r.Status != "online" {
			continue
		}
		if r.CPU == nil || r.MaxCPU == nil || r.Mem == nil || r.MaxMem == nil {
			return 0, 0, errors.New("proxmox: a node lacks its CPU or memory figures (does the token have the PVEAuditor role on /?)")
		}
		cpuUsed, cpuAll = cpuUsed+*r.CPU**r.MaxCPU, cpuAll+*r.MaxCPU
		memUsed, memAll = memUsed+*r.Mem, memAll+*r.MaxMem
	}
	if cpuAll == 0 || memAll == 0 {
		// Proxmox leaves out what a token may not read instead of refusing it.
		return 0, 0, errors.New("proxmox: no online node (does the token have the PVEAuditor role on /?)")
	}
	return cpuUsed / cpuAll * 100, memUsed / memAll * 100, nil
}
