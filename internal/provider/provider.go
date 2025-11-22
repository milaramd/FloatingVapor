package provider

import "context"

// MachineType describes a VM shape offered by a provider.
type MachineType struct {
	Name         string
	VCPU         int
	MemoryGB     int
	PricePerHour float64
	Region       string
	HasGPU       bool
}

// CloudProvider exposes the minimal capabilities the control plane needs.
type CloudProvider interface {
	Name() string
	ListMachineTypes(ctx context.Context) ([]MachineType, error)
}
