package auth

import (
	"gandi.icu/agent-desk/api/auth"
	authservice "gandi.icu/agent-desk/internal/service/auth"
)

type ControllerV1 struct {
	service *authservice.Service
}

func NewV1(service *authservice.Service) auth.IAuthV1 {
	return &ControllerV1{service: service}
}
