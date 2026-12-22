package task

import (
	"gandi.icu/agent-desk/api/task"
	taskservice "gandi.icu/agent-desk/internal/service/task"
)

type ControllerV1 struct {
	service *taskservice.Service
}

func NewV1(service *taskservice.Service) task.ITaskV1 {
	return &ControllerV1{service: service}
}
