// Package policy loads immutable, server-owned provisioning configuration.
package policy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	orgapp "github.com/dexotic/dexotic-lms/internal/organization/application"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

type entry struct {
	PlanName            string   `json:"planName"`
	BranchCode          string   `json:"branchCode"`
	Timezone            string   `json:"timezone"`
	OwnerRoleKey        string   `json:"ownerRoleKey"`
	OwnerRoleName       string   `json:"ownerRoleName"`
	OwnerPermissionKeys []string `json:"ownerPermissionKeys"`
}

type Snapshot struct{ entries map[domain.Preset]entry }

// Parse accepts an object keyed by preset. No configuration means provisioning
// stays disabled. The resulting snapshot cannot be mutated by its callers.
func Parse(raw string) (*Snapshot, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("invalid provisioning policy object")
	}
	entries := make(map[domain.Preset]entry)
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok {
			return nil, fmt.Errorf("invalid provisioning preset")
		}
		preset := domain.Preset(name)
		if err := domain.ValidatePreset(preset); err != nil {
			return nil, fmt.Errorf("unsupported provisioning preset %q", name)
		}
		if _, exists := entries[preset]; exists {
			return nil, fmt.Errorf("duplicate provisioning preset %q", name)
		}
		var value entry
		if err := decoder.Decode(&value); err != nil {
			return nil, fmt.Errorf("invalid provisioning policy for %q", name)
		}
		if err := validate(value); err != nil {
			return nil, fmt.Errorf("invalid provisioning policy for %q: %w", name, err)
		}
		entries[preset] = value
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, fmt.Errorf("invalid provisioning policy object")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return nil, fmt.Errorf("invalid trailing provisioning configuration")
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("provisioning policy has no presets")
	}
	return &Snapshot{entries: entries}, nil
}

func validate(v entry) error {
	clean := func(value string) bool { return value != "" && value == strings.TrimSpace(value) }
	if !clean(v.PlanName) {
		return fmt.Errorf("plan is required")
	}
	return orgapp.ValidateBootstrapConfiguration(orgapp.BootstrapConfiguration{BranchCode: v.BranchCode, Timezone: v.Timezone, OwnerRoleKey: v.OwnerRoleKey, OwnerRoleName: v.OwnerRoleName, OwnerPermissionKeys: v.OwnerPermissionKeys})
}

func (s *Snapshot) InitialPlan(_ context.Context, preset domain.Preset) (string, error) {
	if s != nil {
		if v, ok := s.entries[preset]; ok {
			return v.PlanName, nil
		}
	}
	return "", apperror.New(apperror.CodeUnavailable, "provisioning policy unavailable")
}

func (s *Snapshot) ForPreset(_ context.Context, preset string) (orgapp.BootstrapConfiguration, error) {
	if s != nil {
		if v, ok := s.entries[domain.Preset(preset)]; ok {
			return orgapp.BootstrapConfiguration{BranchCode: v.BranchCode, Timezone: v.Timezone, OwnerRoleKey: v.OwnerRoleKey, OwnerRoleName: v.OwnerRoleName, OwnerPermissionKeys: append([]string(nil), v.OwnerPermissionKeys...)}, nil
		}
	}
	return orgapp.BootstrapConfiguration{}, apperror.New(apperror.CodeUnavailable, "provisioning policy unavailable")
}
