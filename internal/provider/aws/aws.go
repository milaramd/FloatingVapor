package aws

import (
	"context"

	"hackeps/internal/provider"
)

type Provider struct{}

func New() *Provider {
	return &Provider{}
}

func (p *Provider) Name() string {
	return "aws"
}

func (p *Provider) ListMachineTypes(ctx context.Context) ([]provider.MachineType, error) {
	_ = ctx
	return []provider.MachineType{
		{Name: "t3.micro", VCPU: 2, MemoryGB: 1, PricePerHour: 0.0104, Region: "us-east-1"},
		{Name: "t3.medium", VCPU: 2, MemoryGB: 4, PricePerHour: 0.0416, Region: "us-east-1"},
		{Name: "m6g.large", VCPU: 2, MemoryGB: 8, PricePerHour: 0.077, Region: "eu-west-1"},
		{Name: "g5.xlarge", VCPU: 4, MemoryGB: 16, PricePerHour: 1.006, Region: "us-east-1", HasGPU: true},
	}, nil
}
