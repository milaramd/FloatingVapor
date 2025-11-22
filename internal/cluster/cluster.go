package cluster

import (
	"context"
	"errors"
	"sort"

	"hackeps/internal/provider"
)

// Requirement describes the resources each node should provide.
type Requirement struct {
	VCPU     int
	MemoryGB int
	GPU      bool
}

// Choice indicates a selected provider and machine type.
type Choice struct {
	Provider string
	Type     provider.MachineType
}

// Plan returns a list of instances that satisfy the requirement, preferring the cheapest.
func Plan(ctx context.Context, count int, req Requirement, providers []provider.CloudProvider) ([]Choice, error) {
	if count <= 0 {
		return nil, errors.New("count must be > 0")
	}

	var candidates []Choice
	for _, p := range providers {
		types, err := p.ListMachineTypes(ctx)
		if err != nil {
			return nil, err
		}
		for _, mt := range types {
			if meetsRequirement(mt, req) {
				candidates = append(candidates, Choice{Provider: p.Name(), Type: mt})
			}
		}
	}

	if len(candidates) == 0 {
		return nil, errors.New("no machine types match requirement")
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Type.PricePerHour < candidates[j].Type.PricePerHour
	})

	choices := make([]Choice, 0, count)
	for i := 0; i < count; i++ {
		choices = append(choices, candidates[i%len(candidates)])
	}
	return choices, nil
}

func meetsRequirement(mt provider.MachineType, req Requirement) bool {
	if mt.VCPU < req.VCPU {
		return false
	}
	if mt.MemoryGB < req.MemoryGB {
		return false
	}
	if req.GPU && !mt.HasGPU {
		return false
	}
	return true
}
