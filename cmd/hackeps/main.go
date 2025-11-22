package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	awsapi "hackeps/internal/awsapi"
	"hackeps/internal/cluster"
	"hackeps/internal/edge"
	gcpapi "hackeps/internal/gcp"
	"hackeps/internal/provider"
	"hackeps/internal/provider/aws"
	gcpprov "hackeps/internal/provider/gcp"
)

const version = "0.1.0"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	ctx := context.Background()
	cmd := os.Args[1]
	args := os.Args[2:]

	edgeMgr := edge.NewManager()
	providers := []provider.CloudProvider{aws.New(), gcpprov.New()}

	switch cmd {
	case "version":
		fmt.Println(version)
	case "list-machines":
		runListMachines(ctx, providers, args)
	case "plan-cluster":
		runPlanCluster(ctx, providers, args)
	case "edge-register":
		runEdgeRegister(edgeMgr, args)
	case "edge-list":
		runEdgeList(edgeMgr)
	case "edge-remove":
		runEdgeRemove(edgeMgr, args)
	case "gcp-find-instance":
		runGCPFindInstance(ctx, args)
	case "gcp-create-instance":
		runGCPCreateInstance(ctx, args)
	case "gcp-list-instances":
		runGCPListInstances(ctx, args)
	case "gcp-delete-instance":
		runGCPDeleteInstance(ctx, args)
	case "aws-list-instance-types":
		runAWSListInstanceTypes(ctx, args)
	case "aws-list-instances":
		runAWSListInstances(ctx, args)
	case "aws-create-instance":
		runAWSCreateInstance(ctx, args)
	case "aws-delete-instance":
		runAWSTerminateInstance(ctx, args)
	default:
		fmt.Printf("unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func runListMachines(ctx context.Context, providers []provider.CloudProvider, args []string) {
	fs := flag.NewFlagSet("list-machines", flag.ExitOnError)
	var providerName string
	fs.StringVar(&providerName, "provider", "", "filter by provider (aws|gcp)")
	fs.Parse(args)

	for _, p := range providers {
		if providerName != "" && p.Name() != providerName {
			continue
		}
		fmt.Printf("Provider: %s\n", strings.ToUpper(p.Name()))
		types, err := p.ListMachineTypes(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to list machine types for %s: %v\n", p.Name(), err)
			continue
		}
		for _, mt := range types {
			gpu := ""
			if mt.HasGPU {
				gpu = " (GPU)"
			}
			fmt.Printf("  - %s: %dvCPU, %dGB RAM, $%.4f/h, region=%s%s\n", mt.Name, mt.VCPU, mt.MemoryGB, mt.PricePerHour, mt.Region, gpu)
		}
	}
}

func runPlanCluster(ctx context.Context, providers []provider.CloudProvider, args []string) {
	fs := flag.NewFlagSet("plan-cluster", flag.ExitOnError)
	var count int
	var vcpu int
	var mem int
	var gpu bool
	fs.IntVar(&count, "count", 2, "number of nodes")
	fs.IntVar(&vcpu, "vcpu", 2, "minimum vCPU per node")
	fs.IntVar(&mem, "memory", 4, "minimum memory (GB) per node")
	fs.BoolVar(&gpu, "gpu", false, "require GPU nodes")
	fs.Parse(args)

	choices, err := cluster.Plan(ctx, count, cluster.Requirement{
		VCPU:     vcpu,
		MemoryGB: mem,
		GPU:      gpu,
	}, providers)
	if err != nil {
		fmt.Fprintf(os.Stderr, "planning failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Planned %d nodes:\n", count)
	for i, choice := range choices {
		fmt.Printf("  %d) %s -> %s (%dvCPU, %dGB, $%.4f/h)\n", i+1, strings.ToUpper(choice.Provider), choice.Type.Name, choice.Type.VCPU, choice.Type.MemoryGB, choice.Type.PricePerHour)
	}
}

func runEdgeRegister(edgeMgr *edge.Manager, args []string) {
	fs := flag.NewFlagSet("edge-register", flag.ExitOnError)
	var name, address, owner string
	fs.StringVar(&name, "name", "", "friendly name for the node")
	fs.StringVar(&address, "addr", "", "host:port or IP")
	fs.StringVar(&owner, "owner", "", "who owns this node")
	fs.Parse(args)

	if name == "" || address == "" {
		fmt.Fprintln(os.Stderr, "name and addr are required")
		os.Exit(1)
	}

	edgeMgr.Register(edge.Node{
		Name:    name,
		Address: address,
		Owner:   owner,
	})
	fmt.Printf("edge node registered: %s (%s)\n", name, address)
}

func runEdgeList(edgeMgr *edge.Manager) {
	nodes := edgeMgr.List()
	if len(nodes) == 0 {
		fmt.Println("no edge nodes registered")
		return
	}
	fmt.Println("Edge nodes:")
	for _, n := range nodes {
		fmt.Printf("  - %s: %s (owner=%s)\n", n.Name, n.Address, n.Owner)
	}
}

func runEdgeRemove(edgeMgr *edge.Manager, args []string) {
	fs := flag.NewFlagSet("edge-remove", flag.ExitOnError)
	var name string
	fs.StringVar(&name, "name", "", "name of the node to remove")
	fs.Parse(args)

	if name == "" {
		fmt.Fprintln(os.Stderr, "name is required")
		os.Exit(1)
	}
	edgeMgr.Deregister(name)
	fmt.Printf("removed edge node: %s\n", name)
}

func printUsage() {
	fmt.Println("Usage: hackeps <command> [flags]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  version                  Show CLI version")
	fmt.Println("  list-machines [--provider aws|gcp]")
	fmt.Println("                           List available machine types")
	fmt.Println("  plan-cluster [--count N --vcpu N --memory GB --gpu]")
	fmt.Println("                           Plan a cluster given constraints")
	fmt.Println("  edge-register --name NAME --addr HOST:PORT [--owner USER]")
	fmt.Println("                           Register an edge node")
	fmt.Println("  edge-list                List edge nodes")
	fmt.Println("  edge-remove --name NAME  Remove an edge node")
	fmt.Println("  gcp-find-instance --credentials FILE --zone Z --region R --cpus N --ram GB")
	fmt.Println("                           Find GCP machine types matching CPU/RAM")
	fmt.Println("  gcp-create-instance --credentials FILE --zone Z --name NAME --machine-type TYPE [--ssh-key \"user:ssh-rsa AAA...\"]")
	fmt.Println("                           Create a GCP instance (Debian 11 base)")
	fmt.Println("  gcp-list-instances --credentials FILE [--zone Z] [--team-name PREFIX]")
	fmt.Println("                           List GCP instances in one or all zones")
	fmt.Println("  gcp-delete-instance --credentials FILE --name NAME [--zone Z]")
	fmt.Println("                           Delete a GCP instance (searches all zones if none provided)")
	fmt.Println("  aws-list-instance-types --region REGION [--vcpu N] [--memory GB]")
	fmt.Println("                           List AWS instance types (filters optional)")
	fmt.Println("  aws-list-instances --region REGION")
	fmt.Println("                           List AWS instances in the region")
	fmt.Println("  aws-create-instance --region REGION --name NAME --instance-type TYPE --ami AMI [--key-name KEY]")
	fmt.Println("                           Create an AWS instance with provided AMI")
	fmt.Println("  aws-delete-instance --region REGION --id INSTANCE_ID")
	fmt.Println("                           Terminate an AWS instance by ID")
}

func runGCPFindInstance(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("gcp-find-instance", flag.ExitOnError)
	var credsPath, zone, region string
	var cpus, ram int
	fs.StringVar(&credsPath, "credentials", "", "path to GCP JSON credentials")
	fs.StringVar(&zone, "zone", "", "zone (e.g. us-central1-a)")
	fs.StringVar(&region, "region", "", "region (unused, for parity with python example)")
	fs.IntVar(&cpus, "cpus", 0, "exact CPU count required")
	fs.IntVar(&ram, "ram", 0, "exact RAM (GB) required")
	fs.Parse(args)

	if credsPath == "" || zone == "" || region == "" || cpus == 0 || ram == 0 {
		fmt.Fprintln(os.Stderr, "--credentials, --zone, --region, --cpus, and --ram are required")
		os.Exit(1)
	}

	projectID, err := loadProjectID(credsPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("GOOGLE_APPLICATION_CREDENTIALS", credsPath)

	fmt.Printf("Region: %s\n", region)
	fmt.Printf("Searching machine types in %s for %d CPUs / %d GB RAM...\n", zone, cpus, ram)
	matches, err := gcpapi.FindInstances(ctx, projectID, zone, int64(cpus), float64(ram))
	if err != nil {
		fmt.Fprintf(os.Stderr, "search failed: %v\n", err)
		os.Exit(1)
	}

	if len(matches) == 0 {
		fmt.Println("No compatible machine types found.")
		return
	}

	fmt.Printf("Found %d compatible machine type(s):\n", len(matches))
	for _, mt := range matches {
		fmt.Printf("  - %s: %d CPUs, %.2f GB RAM\n    %s\n", mt.Name, mt.CPUs, mt.RAMGB, mt.Description)
	}
}

func runGCPCreateInstance(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("gcp-create-instance", flag.ExitOnError)
	var credsPath, zone, name, machineType, sshKey string
	fs.StringVar(&credsPath, "credentials", "", "path to GCP JSON credentials")
	fs.StringVar(&zone, "zone", "", "zone (e.g. us-central1-a)")
	fs.StringVar(&name, "name", "", "instance name")
	fs.StringVar(&machineType, "machine-type", "", "GCP machine type (e.g. e2-medium)")
	fs.StringVar(&sshKey, "ssh-key", "", "ssh key metadata (user:ssh-rsa AAA...)")
	fs.Parse(args)

	if credsPath == "" || zone == "" || name == "" || machineType == "" {
		fmt.Fprintln(os.Stderr, "--credentials, --zone, --name, and --machine-type are required")
		os.Exit(1)
	}

	projectID, err := loadProjectID(credsPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("GOOGLE_APPLICATION_CREDENTIALS", credsPath)

	fmt.Printf("Creating instance %s in %s (%s)...\n", name, zone, machineType)
	info, err := gcpapi.CreateInstance(ctx, projectID, zone, name, machineType, sshKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "creation failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Instance created: %s (%s)\n", info.Name, info.MachineType)
	if info.PublicIP != "" {
		fmt.Printf("  Public IP: %s\n", info.PublicIP)
	}
	if info.InternalIP != "" {
		fmt.Printf("  Internal IP: %s\n", info.InternalIP)
	}
	fmt.Printf("  Status: %s\n", info.Status)
}

func runGCPListInstances(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("gcp-list-instances", flag.ExitOnError)
	var credsPath, zone, team string
	fs.StringVar(&credsPath, "credentials", "", "path to GCP JSON credentials")
	fs.StringVar(&zone, "zone", "", "zone to scope listings (optional)")
	fs.StringVar(&team, "team-name", "", "optional prefix filter for instance names")
	fs.Parse(args)

	if credsPath == "" {
		fmt.Fprintln(os.Stderr, "--credentials is required")
		os.Exit(1)
	}

	projectID, err := loadProjectID(credsPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("GOOGLE_APPLICATION_CREDENTIALS", credsPath)

	insts, err := gcpapi.ListInstances(ctx, projectID, zone, team)
	if err != nil {
		fmt.Fprintf(os.Stderr, "list failed: %v\n", err)
		os.Exit(1)
	}

	if len(insts) == 0 {
		fmt.Println("No instances found.")
		return
	}

	for zoneName, list := range insts {
		fmt.Printf("Zone: %s (%d instance(s))\n", zoneName, len(list))
		for _, inst := range list {
			status := inst.Status
			fmt.Printf("  - %s [%s]\n", inst.Name, status)
			fmt.Printf("    Type: %s\n", inst.MachineType)
			if inst.InternalIP != "" {
				fmt.Printf("    Internal IP: %s\n", inst.InternalIP)
			}
			if inst.PublicIP != "" {
				fmt.Printf("    Public IP: %s\n", inst.PublicIP)
			}
			if inst.CreationTimestamp != "" {
				fmt.Printf("    Created: %s\n", inst.CreationTimestamp)
			}
		}
		fmt.Println()
	}
}

func runGCPDeleteInstance(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("gcp-delete-instance", flag.ExitOnError)
	var credsPath, name, zone string
	fs.StringVar(&credsPath, "credentials", "", "path to GCP JSON credentials")
	fs.StringVar(&name, "name", "", "instance name")
	fs.StringVar(&zone, "zone", "", "zone (optional, will search all zones if empty)")
	fs.Parse(args)

	if credsPath == "" || name == "" {
		fmt.Fprintln(os.Stderr, "--credentials and --name are required")
		os.Exit(1)
	}

	projectID, err := loadProjectID(credsPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("GOOGLE_APPLICATION_CREDENTIALS", credsPath)

	if zone != "" {
		if err := gcpapi.DeleteInstance(ctx, projectID, zone, name); err != nil {
			fmt.Fprintf(os.Stderr, "delete failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Instance %s deleted in zone %s\n", name, zone)
		return
	}

	zoneDeleted, err := gcpapi.FindAndDeleteInstance(ctx, projectID, name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "delete failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Instance %s deleted from zone %s\n", name, zoneDeleted)
}

type credentials struct {
	ProjectID string `json:"project_id"`
}

func loadProjectID(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading credentials: %w", err)
	}
	var c credentials
	if err := json.Unmarshal(content, &c); err != nil {
		return "", fmt.Errorf("parsing credentials: %w", err)
	}
	if c.ProjectID == "" {
		return "", fmt.Errorf("project_id missing in credentials file")
	}
	return c.ProjectID, nil
}

func runAWSListInstanceTypes(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("aws-list-instance-types", flag.ExitOnError)
	var region string
	var vcpu int
	var memory int
	fs.StringVar(&region, "region", "", "AWS region (e.g. us-east-1)")
	fs.IntVar(&vcpu, "vcpu", 0, "minimum vCPU")
	fs.IntVar(&memory, "memory", 0, "minimum memory (GB)")
	fs.Parse(args)

	if region == "" {
		fmt.Fprintln(os.Stderr, "--region is required")
		os.Exit(1)
	}

	types, err := awsapi.ListInstanceTypes(ctx, region, int32(vcpu), float64(memory))
	if err != nil {
		fmt.Fprintf(os.Stderr, "list failed: %v\n", err)
		os.Exit(1)
	}
	if len(types) == 0 {
		fmt.Println("No instance types matched the filters.")
		return
	}
	for _, t := range types {
		gpu := ""
		if t.SupportedGPU {
			gpu = " (GPU)"
		}
		fmt.Printf("- %s: %d vCPU, %.2f GB%s\n", t.Name, t.VCPU, t.MemoryGB, gpu)
	}
}

func runAWSListInstances(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("aws-list-instances", flag.ExitOnError)
	var region string
	fs.StringVar(&region, "region", "", "AWS region (e.g. us-east-1)")
	fs.Parse(args)

	if region == "" {
		fmt.Fprintln(os.Stderr, "--region is required")
		os.Exit(1)
	}

	insts, err := awsapi.ListInstances(ctx, region)
	if err != nil {
		fmt.Fprintf(os.Stderr, "list failed: %v\n", err)
		os.Exit(1)
	}
	if len(insts) == 0 {
		fmt.Println("No instances found.")
		return
	}
	for _, inst := range insts {
		name := inst.Name
		if name == "" {
			name = "(no Name tag)"
		}
		fmt.Printf("- %s (%s): %s [%s] private=%s public=%s\n", name, inst.ID, inst.Type, inst.State, inst.PrivateIP, inst.PublicIP)
	}
}

func runAWSCreateInstance(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("aws-create-instance", flag.ExitOnError)
	var region, name, instanceType, ami, keyName string
	fs.StringVar(&region, "region", "", "AWS region (e.g. us-east-1)")
	fs.StringVar(&name, "name", "", "Name tag for the instance")
	fs.StringVar(&instanceType, "instance-type", "", "EC2 instance type (e.g. t3.micro)")
	fs.StringVar(&ami, "ami", "", "AMI ID to use (required)")
	fs.StringVar(&keyName, "key-name", "", "EC2 key pair name (optional)")
	fs.Parse(args)

	if region == "" || instanceType == "" || ami == "" {
		fmt.Fprintln(os.Stderr, "--region, --instance-type, and --ami are required")
		os.Exit(1)
	}

	inst, err := awsapi.CreateInstance(ctx, region, name, instanceType, ami, keyName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Instance launched: %s (%s)\n", inst.ID, inst.Type)
	if inst.Name != "" {
		fmt.Printf("  Name: %s\n", inst.Name)
	}
	if inst.PublicIP != "" {
		fmt.Printf("  Public IP: %s\n", inst.PublicIP)
	}
	if inst.PrivateIP != "" {
		fmt.Printf("  Private IP: %s\n", inst.PrivateIP)
	}
}

func runAWSTerminateInstance(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("aws-delete-instance", flag.ExitOnError)
	var region, id string
	fs.StringVar(&region, "region", "", "AWS region (e.g. us-east-1)")
	fs.StringVar(&id, "id", "", "Instance ID (i-xxxxxxxx)")
	fs.Parse(args)

	if region == "" || id == "" {
		fmt.Fprintln(os.Stderr, "--region and --id are required")
		os.Exit(1)
	}

	if err := awsapi.TerminateInstance(ctx, region, id); err != nil {
		fmt.Fprintf(os.Stderr, "terminate failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Termination requested for instance %s\n", id)
}
