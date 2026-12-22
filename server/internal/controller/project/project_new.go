package project

import (
	"gandi.icu/agent-desk/api/project"
	projectservice "gandi.icu/agent-desk/internal/service/project"
)

type ControllerV1 struct {
	service *projectservice.Service
}

func NewV1(service *projectservice.Service) project.IProjectV1 {
	return &ControllerV1{service: service}
}
