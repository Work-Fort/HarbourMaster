package domain

import "time"

type ResourceStatus string

const (
	StatusCreated ResourceStatus = "created"
	StatusSkipped ResourceStatus = "skipped"
)

type ResourceLine struct {
	Name   string
	Status ResourceStatus
	Detail string
}

type BootstrapReport struct {
	Lines []ResourceLine
}

type ServiceStatus struct {
	Name            string
	RunningReplicas uint64
	DesiredReplicas uint64
	TaskState       string
	Health          string
	LastTaskError   string
}

type DeployResult struct {
	StackName string
	Services  []ServiceStatus
	Elapsed   time.Duration
}
