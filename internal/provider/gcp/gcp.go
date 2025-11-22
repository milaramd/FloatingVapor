package gcp

import (
	"context"

	"hackeps/internal/provider"
)

type Provider struct{}

func New() *Provider {
	return &Provider{}
}

func (p *Provider) Name() string {
	return "gcp"
}

func (p *Provider) ListMachineTypes(ctx context.Context) ([]provider.MachineType, error) {
	_ = ctx
	return []provider.MachineType{
		{Name: "e2-medium", VCPU: 2, MemoryGB: 4, PricePerHour: 0.0336, Region: "us-central1"},
		{Name: "n2-standard-4", VCPU: 4, MemoryGB: 16, PricePerHour: 0.221, Region: "europe-west1"},
		{Name: "a2-highgpu-1g", VCPU: 12, MemoryGB: 85, PricePerHour: 1.026, Region: "us-west1", HasGPU: true},
	}, nil
}
