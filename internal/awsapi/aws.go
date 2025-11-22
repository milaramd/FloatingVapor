package awsapi

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

// InstanceType describes a subset of EC2 instance type fields.
type InstanceType struct {
	Name         string
	VCPU         int32
	MemoryGB     float64
	BareMetal    bool
	SupportedGPU bool
}

// Instance holds basic EC2 instance info.
type Instance struct {
	ID        string
	Name      string
	State     string
	Type      string
	PrivateIP string
	PublicIP  string
	AZ        string
}

// ListInstanceTypes returns instance types in a region, optionally filtering by min vCPU and memory.
func ListInstanceTypes(ctx context.Context, region string, minVCPU int32, minMemoryGB float64) ([]InstanceType, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("loading AWS config: %w", err)
	}
	client := ec2.NewFromConfig(cfg)

	var out []InstanceType
	var nextToken *string
	for {
		resp, err := client.DescribeInstanceTypes(ctx, &ec2.DescribeInstanceTypesInput{
			NextToken: nextToken,
			Filters: []types.Filter{
				{
					Name:   aws.String("supported-usage-class"),
					Values: []string{"on-demand"},
				},
			},
		})
		if err != nil {
			return nil, fmt.Errorf("describe instance types: %w", err)
		}

		for _, it := range resp.InstanceTypes {
			memGB := float64(aws.ToInt32(it.MemoryInfo.SizeInMiB)) / 1024.0
			if minVCPU > 0 && aws.ToInt32(it.VCpuInfo.DefaultVCpus) < minVCPU {
				continue
			}
			if minMemoryGB > 0 && memGB < minMemoryGB {
				continue
			}
			out = append(out, InstanceType{
				Name:         string(it.InstanceType),
				VCPU:         aws.ToInt32(it.VCpuInfo.DefaultVCpus),
				MemoryGB:     memGB,
				BareMetal:    it.BareMetal != nil && aws.ToBool(it.BareMetal),
				SupportedGPU: len(it.GpuInfo) > 0,
			})
		}

		if resp.NextToken == nil {
			break
		}
		nextToken = resp.NextToken
	}

	return out, nil
}

// CreateInstance launches an EC2 instance. AMI ID is required; security groups and subnet default to AWS defaults.
func CreateInstance(ctx context.Context, region, name, instanceType, ami, keyName string) (*Instance, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("loading AWS config: %w", err)
	}
	client := ec2.NewFromConfig(cfg)

	input := &ec2.RunInstancesInput{
		ImageId:      aws.String(ami),
		InstanceType: types.InstanceType(instanceType),
		MinCount:     aws.Int32(1),
		MaxCount:     aws.Int32(1),
	}
	if keyName != "" {
		input.KeyName = aws.String(keyName)
	}

	resp, err := client.RunInstances(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("run instances: %w", err)
	}
	if len(resp.Instances) == 0 {
		return nil, fmt.Errorf("no instances returned")
	}

	instID := aws.ToString(resp.Instances[0].InstanceId)
	// add Name tag
	if name != "" {
		_, _ = client.CreateTags(ctx, &ec2.CreateTagsInput{
			Resources: []string{instID},
			Tags: []types.Tag{
				{Key: aws.String("Name"), Value: aws.String(name)},
			},
		})
	}

	desc, err := client.DescribeInstances(ctx, &ec2.DescribeInstancesInput{
		InstanceIds: []string{instID},
	})
	if err != nil || len(desc.Reservations) == 0 || len(desc.Reservations[0].Instances) == 0 {
		return &Instance{ID: instID}, nil
	}

	return toInstance(desc.Reservations[0].Instances[0]), nil
}

// ListInstances returns EC2 instances in the given region.
func ListInstances(ctx context.Context, region string) ([]Instance, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("loading AWS config: %w", err)
	}
	client := ec2.NewFromConfig(cfg)

	var results []Instance
	var nextToken *string
	for {
		resp, err := client.DescribeInstances(ctx, &ec2.DescribeInstancesInput{
			NextToken: nextToken,
		})
		if err != nil {
			return nil, fmt.Errorf("describe instances: %w", err)
		}

		for _, res := range resp.Reservations {
			for _, inst := range res.Instances {
				results = append(results, *toInstance(inst))
			}
		}

		if resp.NextToken == nil {
			break
		}
		nextToken = resp.NextToken
	}

	return results, nil
}

// TerminateInstance terminates a single EC2 instance by ID.
func TerminateInstance(ctx context.Context, region, instanceID string) error {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return fmt.Errorf("loading AWS config: %w", err)
	}
	client := ec2.NewFromConfig(cfg)

	_, err = client.TerminateInstances(ctx, &ec2.TerminateInstancesInput{
		InstanceIds: []string{instanceID},
	})
	if err != nil {
		return fmt.Errorf("terminate instance: %w", err)
	}
	return nil
}

func toInstance(inst types.Instance) *Instance {
	item := &Instance{
		ID:   aws.ToString(inst.InstanceId),
		Type: string(inst.InstanceType),
		State: func() string {
			if inst.State != nil {
				return string(inst.State.Name)
			}
			return ""
		}(),
		AZ:        aws.ToString(inst.Placement.AvailabilityZone),
		PrivateIP: aws.ToString(inst.PrivateIpAddress),
		PublicIP:  aws.ToString(inst.PublicIpAddress),
	}
	for _, tag := range inst.Tags {
		if aws.ToString(tag.Key) == "Name" {
			item.Name = aws.ToString(tag.Value)
			break
		}
	}
	return item
}
