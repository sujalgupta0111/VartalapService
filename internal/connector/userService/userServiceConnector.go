package userService

import (
	"VartalapService/internal/config"
	"VartalapService/internal/connector"
	"VartalapService/internal/dtos/response"
	"context"
	"errors"
	"strings"
)

const getUsersEndpoint = "/user/getUsers"

type UserServiceConnector struct {
	userServiceClient *connector.Client
}

func NewUserServiceConnector(cfg *config.Config) *UserServiceConnector {
	return &UserServiceConnector{
		userServiceClient: connector.NewClient(cfg.UserServiceURL),
	}
}

func (usc *UserServiceConnector) GetUserDetails(ctx context.Context, token string, userIDs []string) ([]response.UserDetailsResponse, error) {
	if len(userIDs) == 0 {
		return []response.UserDetailsResponse{}, nil
	}

	normalizedToken := strings.TrimSpace(token)
	if strings.EqualFold(normalizedToken, "Bearer") {
		normalizedToken = ""
	} else if len(normalizedToken) >= 7 && strings.EqualFold(normalizedToken[:7], "Bearer ") {
		normalizedToken = strings.TrimSpace(normalizedToken[7:])
	}
	if normalizedToken == "" {
		return nil, errors.New("authorization token is required")
	}

	userDetails := []response.UserDetailsResponse{}

	headers := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + normalizedToken,
	}
	err := usc.userServiceClient.Post(ctx, getUsersEndpoint, headers, userIDs, &userDetails)
	if err != nil {
		return nil, err
	}

	return userDetails, nil
}
