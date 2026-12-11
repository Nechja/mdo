package ports

import (
	"context"
	"time"
)

type Release struct {
	Version string
	Commit  string
	BuiltAt time.Time
}

type UpdateRoute int

const (
	UpdateInPlace UpdateRoute = iota
	UpdateByCommand
)

type UpdatePlan struct {
	Route   UpdateRoute
	Shell   string
	Command string
}

type Updates interface {
	Latest(ctx context.Context) (Release, error)
	Plan() UpdatePlan
	Install(ctx context.Context) error
}
