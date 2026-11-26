package scenarios

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

type Spec struct {
	Description string `json:"description"`
	DelayMS     int    `json:"delay_ms"`
	Status      int    `json:"status"`
	Code        string `json:"code"`
	Message     string `json:"message"`
}

type Registry struct {
	mu       sync.RWMutex
	active   string
	byName   map[string]Spec
}

func LoadFile(path, defaultName string) (*Registry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var byName map[string]Spec
	if err := json.Unmarshal(raw, &byName); err != nil {
		return nil, err
	}
	if _, ok := byName[defaultName]; !ok {
		return nil, fmt.Errorf("default scenario %q missing", defaultName)
	}
	return &Registry{active: defaultName, byName: byName}, nil
}

func DefaultInMemory(defaultName string) *Registry {
	return &Registry{
		active: defaultName,
		byName: map[string]Spec{
			"ok":          {Description: "ok", DelayMS: 0},
			"delay":       {Description: "delay", DelayMS: 500},
			"unavailable": {Description: "503", Status: 503, Code: "temporarily_unavailable", Message: "Try again later."},
			"rate_limit":  {Description: "429", Status: 429, Code: "rate_limited", Message: "Slow down and retry."},
		},
	}
}

func (r *Registry) Active() (string, Spec) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.active, r.byName[r.active]
}

func (r *Registry) SetActive(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byName[name]; !ok {
		return fmt.Errorf("unknown scenario %q", name)
	}
	r.active = name
	return nil
}

func (r *Registry) Resolve(override string) Spec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if override != "" {
		if s, ok := r.byName[override]; ok {
			return s
		}
	}
	return r.byName[r.active]
}

func Apply(spec Spec) (blocked bool, status int, code, message string) {
	if spec.DelayMS > 0 {
		time.Sleep(time.Duration(spec.DelayMS) * time.Millisecond)
	}
	if spec.Status >= 400 {
		return true, spec.Status, spec.Code, spec.Message
	}
	return false, 0, "", ""
}
