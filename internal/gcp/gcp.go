package gcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	compute "cloud.google.com/go/compute/apiv1"
	"cloud.google.com/go/compute/apiv1/computepb"
	"google.golang.org/api/iterator"
	"google.golang.org/protobuf/proto"
)

// MachineType holds the subset of fields we surface from GCP shapes.
type MachineType struct {
	Name        string
	CPUs        int64
	RAMGB       float64
	Description string
}

// Instance holds display-friendly data for a VM.
type Instance struct {
	Name              string
	Status            string
	MachineType       string
	Zone              string
	InternalIP        string
	PublicIP          string
	CreationTimestamp string
}

// FindInstances lists machine types in a zone matching the requested CPUs and RAM.
func FindInstances(ctx context.Context, projectID, zone string, cpus int64, ramGB float64) ([]MachineType, error) {
	client, err := compute.NewMachineTypesRESTClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating machine types client: %w", err)
	}
	defer client.Close()

	req := &computepb.ListMachineTypesRequest{
		Project: projectID,
		Zone:    zone,
	}

	var matches []MachineType
	it := client.List(ctx, req)
	for {
		mt, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing machine types: %w", err)
		}

		memGB := float64(mt.GetMemoryMb()) / 1024.0
		if mt.GetGuestCpus() == cpus && memGB == ramGB {
			matches = append(matches, MachineType{
				Name:        mt.GetName(),
				CPUs:        mt.GetGuestCpus(),
				RAMGB:       memGB,
				Description: mt.GetDescription(),
			})
		}
	}

	return matches, nil
}

// CreateInstance provisions a VM with a Debian 11 image and optional SSH key metadata.
func CreateInstance(ctx context.Context, projectID, zone, instanceName, machineType, sshKey string) (*Instance, error) {
	instances, err := compute.NewInstancesRESTClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating instances client: %w", err)
	}
	defer instances.Close()

	zoneOps, err := compute.NewZoneOperationsRESTClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating zone operations client: %w", err)
	}
	defer zoneOps.Close()

	instance := &computepb.Instance{
		Name:        proto.String(instanceName),
		MachineType: proto.String(fmt.Sprintf("zones/%s/machineTypes/%s", zone, machineType)),
		Disks: []*computepb.AttachedDisk{
			{
				Boot:       proto.Bool(true),
				AutoDelete: proto.Bool(true),
				Type:       proto.String("PERSISTENT"),
				InitializeParams: &computepb.AttachedDiskInitializeParams{
					SourceImage: proto.String("projects/debian-cloud/global/images/family/debian-11"),
					DiskSizeGb:  proto.Int64(10),
				},
			},
		},
		NetworkInterfaces: []*computepb.NetworkInterface{
			{
				Name: proto.String("global/networks/default"),
				AccessConfigs: []*computepb.AccessConfig{
					{Name: proto.String("External NAT"), Type: proto.String("ONE_TO_ONE_NAT")},
				},
			},
		},
	}

	if sshKey != "" {
		instance.Metadata = &computepb.Metadata{
			Items: []*computepb.Items{
				{Key: proto.String("ssh-keys"), Value: proto.String(sshKey)},
			},
		}
	}

	req := &computepb.InsertInstanceRequest{
		Project:          projectID,
		Zone:             zone,
		InstanceResource: instance,
	}

	op, err := instances.Insert(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("inserting instance: %w", err)
	}

	waitReq := &computepb.WaitZoneOperationRequest{
		Project:   projectID,
		Zone:      zone,
		Operation: op.GetName(),
	}
	waitOp, err := zoneOps.Wait(ctx, waitReq)
	if err != nil {
		return nil, fmt.Errorf("waiting for insert operation: %w", err)
	}
	if waitOp.GetError() != nil {
		return nil, fmt.Errorf("insert operation error: %v", waitOp.GetError())
	}

	info, err := instances.Get(ctx, &computepb.GetInstanceRequest{
		Project:  projectID,
		Zone:     zone,
		Instance: instanceName,
	})
	if err != nil {
		return nil, fmt.Errorf("fetching created instance: %w", err)
	}

	return toInstance(info, zone), nil
}

// DeleteInstance removes an instance from a specific zone.
func DeleteInstance(ctx context.Context, projectID, zone, instanceName string) error {
	instances, err := compute.NewInstancesRESTClient(ctx)
	if err != nil {
		return fmt.Errorf("creating instances client: %w", err)
	}
	defer instances.Close()

	zoneOps, err := compute.NewZoneOperationsRESTClient(ctx)
	if err != nil {
		return fmt.Errorf("creating zone operations client: %w", err)
	}
	defer zoneOps.Close()

	_, err = instances.Get(ctx, &computepb.GetInstanceRequest{
		Project:  projectID,
		Zone:     zone,
		Instance: instanceName,
	})
	if err != nil {
		return fmt.Errorf("instance %s not found in zone %s: %w", instanceName, zone, err)
	}

	op, err := instances.Delete(ctx, &computepb.DeleteInstanceRequest{
		Project:  projectID,
		Zone:     zone,
		Instance: instanceName,
	})
	if err != nil {
		return fmt.Errorf("deleting instance: %w", err)
	}

	waitReq := &computepb.WaitZoneOperationRequest{
		Project:   projectID,
		Zone:      zone,
		Operation: op.GetName(),
	}
	waitOp, err := zoneOps.Wait(ctx, waitReq)
	if err != nil {
		return fmt.Errorf("waiting for delete operation: %w", err)
	}
	if waitOp.GetError() != nil {
		return fmt.Errorf("delete operation error: %v", waitOp.GetError())
	}
	return nil
}

// FindAndDeleteInstance searches all zones for an instance by name, then deletes it.
func FindAndDeleteInstance(ctx context.Context, projectID, instanceName string) (string, error) {
	zonesClient, err := compute.NewZonesRESTClient(ctx)
	if err != nil {
		return "", fmt.Errorf("creating zones client: %w", err)
	}
	defer zonesClient.Close()

	instances, err := compute.NewInstancesRESTClient(ctx)
	if err != nil {
		return "", fmt.Errorf("creating instances client: %w", err)
	}
	defer instances.Close()

	zReq := &computepb.ListZonesRequest{Project: projectID}
	zoneIt := zonesClient.List(ctx, zReq)
	for {
		zone, err := zoneIt.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("listing zones: %w", err)
		}

		zoneName := zone.GetName()
		_, err = instances.Get(ctx, &computepb.GetInstanceRequest{
			Project:  projectID,
			Zone:     zoneName,
			Instance: instanceName,
		})
		if err != nil {
			continue
		}

		if err := DeleteInstance(ctx, projectID, zoneName, instanceName); err != nil {
			return "", err
		}
		return zoneName, nil
	}

	return "", fmt.Errorf("instance %s not found in any zone", instanceName)
}

// ListInstances returns instances scoped to a zone or across all zones.
func ListInstances(ctx context.Context, projectID, zone, teamPrefix string) (map[string][]Instance, error) {
	instancesClient, err := compute.NewInstancesRESTClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating instances client: %w", err)
	}
	defer instancesClient.Close()

	results := make(map[string][]Instance)

	if zone != "" {
		insts, err := listInstancesInZone(ctx, instancesClient, projectID, zone, teamPrefix)
		if err != nil {
			return nil, err
		}
		results[zone] = insts
		return results, nil
	}

	zonesClient, err := compute.NewZonesRESTClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating zones client: %w", err)
	}
	defer zonesClient.Close()

	zReq := &computepb.ListZonesRequest{Project: projectID}
	zoneIt := zonesClient.List(ctx, zReq)
	for {
		zoneInfo, err := zoneIt.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing zones: %w", err)
		}

		zoneName := zoneInfo.GetName()
		insts, err := listInstancesInZone(ctx, instancesClient, projectID, zoneName, teamPrefix)
		if err != nil {
			continue
		}
		if len(insts) > 0 {
			results[zoneName] = insts
		}
	}

	return results, nil
}

func listInstancesInZone(ctx context.Context, client *compute.InstancesClient, projectID, zone, teamPrefix string) ([]Instance, error) {
	req := &computepb.ListInstancesRequest{
		Project: projectID,
		Zone:    zone,
	}

	var insts []Instance
	it := client.List(ctx, req)
	for {
		inst, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing instances in %s: %w", zone, err)
		}

		if teamPrefix != "" && !strings.HasPrefix(inst.GetName(), teamPrefix) {
			continue
		}
		insts = append(insts, *toInstance(inst, zone))
	}
	return insts, nil
}

func toInstance(inst *computepb.Instance, zone string) *Instance {
	info := &Instance{
		Name:              inst.GetName(),
		Status:            inst.GetStatus(),
		MachineType:       lastSegment(inst.GetMachineType()),
		Zone:              zone,
		CreationTimestamp: formatTime(inst.GetCreationTimestamp()),
	}

	for _, iface := range inst.GetNetworkInterfaces() {
		if iface.GetNetworkIP() != "" {
			info.InternalIP = iface.GetNetworkIP()
		}
		for _, ac := range iface.GetAccessConfigs() {
			if ac.GetNatIP() != "" {
				info.PublicIP = ac.GetNatIP()
			}
		}
	}
	return info
}

func lastSegment(val string) string {
	parts := strings.Split(val, "/")
	return parts[len(parts)-1]
}

func formatTime(ts string) string {
	if ts == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, ts); err == nil {
		return t.Format(time.RFC3339)
	}
	return ts
}
