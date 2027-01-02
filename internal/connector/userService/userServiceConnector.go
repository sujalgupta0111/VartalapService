package userService

import (
	"VartalapService/internal/config"
	"VartalapService/internal/connector"
	"VartalapService/internal/dtos/response"
	"context"
	"errors"
	"strings"
)

const getUsersByIDsEndpoint = "/user/getUsersbyids"

type UserLookup interface {
	GetUserDetails(ctx context.Context, token string, userIDs []string) ([]response.UserDetailsResponse, error)
	GetUserByID(ctx context.Context, token string, userID string) (*response.UserDetailsResponse, error)
}

type UserServiceConnector struct {
	userServiceClient *connector.Client
}

func NewUserServiceConnector(cfg *config.Config) *UserServiceConnector {
	return &UserServiceConnector{
		userServiceClient: connector.NewClient(cfg.UserServiceURL),
	}
}

func normalizeBearerToken(token string) string {
	normalizedToken := strings.TrimSpace(token)
	if strings.EqualFold(normalizedToken, "Bearer") {
		return ""
	}
	if len(normalizedToken) >= 7 && strings.EqualFold(normalizedToken[:7], "Bearer ") {
		return strings.TrimSpace(normalizedToken[7:])
	}
	return normalizedToken
}

func (usc *UserServiceConnector) GetUserDetails(ctx context.Context, token string, userIDs []string) ([]response.UserDetailsResponse, error) {
	if len(userIDs) == 0 {
		return []response.UserDetailsResponse{}, nil
	}
	normalizedToken := normalizeBearerToken(token)

	if normalizedToken == "" {
		return nil, errors.New("authorization token is required")
	}

	var apiResp response.UserServiceAPIResponse[[]response.UserDetailsResponse]

	headers := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + normalizedToken,
	}
	err := usc.userServiceClient.Post(ctx, getUsersByIDsEndpoint, headers, userIDs, &apiResp)
	if err != nil {
		return nil, err
	}

	if apiResp.Data == nil {
		return []response.UserDetailsResponse{}, nil
	}

	return apiResp.Data, nil
}

func (usc *UserServiceConnector) GetUserByID(ctx context.Context, token string, userID string) (*response.UserDetailsResponse, error) {
	trimmedID := strings.TrimSpace(userID)
	if trimmedID == "" {
		return nil, errors.New("user id is required")
	}

	users, err := usc.GetUserDetails(ctx, token, []string{trimmedID})
	if err != nil {
		return nil, err
	}

	for i := range users {
		if strings.EqualFold(strings.TrimSpace(users[i].ID), trimmedID) {
			return &users[i], nil
		}
	}

	return nil, nil
}
