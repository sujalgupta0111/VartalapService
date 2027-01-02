package response

import "time"

type UserServiceAPIResponse[T any] struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	Data      T      `json:"data"`
	Timestamp string `json:"timestamp"`
}

type UserDetailsResponse struct {
	ID           string `json:"id"`
	FirstName    string `json:"firstName"`
	LastName     string `json:"lastName"`
	Username     string `json:"username"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	ProfileImage string `json:"profileImage"`
}

type ContactResponse struct {
	ID             uint      `json:"id"`
	UserID         string    `json:"userId"`
	ContactUserID  string    `json:"contactUserId"`
	Name           string    `json:"name"`
	FirstName      string    `json:"firstName,omitempty"`
	LastName       string    `json:"lastName,omitempty"`
	Username       string    `json:"username,omitempty"`
	Nickname       string    `json:"nickname,omitempty"`
	Email          string    `json:"email,omitempty"`
	Phone          string    `json:"phone,omitempty"`
	ProfileImage   string    `json:"profileImage,omitempty"`
	IsStartTalking bool      `json:"isStartTalking"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type APIResponse[T any] struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    T      `json:"data,omitempty"`
}

type ContactProfileSummary struct {
	Name         string `json:"name"`
	FirstName    string `json:"firstName,omitempty"`
	LastName     string `json:"lastName,omitempty"`
	Username     string `json:"username,omitempty"`
	Email        string `json:"email,omitempty"`
	Phone        string `json:"phone,omitempty"`
	ProfileImage string `json:"profileImage,omitempty"`
}

type StartTalkingResponse struct {
	ContactID      uint                  `json:"contactId"`
	ContactUserID  string                `json:"contactUserId"`
	IsStartTalking bool                  `json:"isStartTalking"`
	Profile        ContactProfileSummary `json:"profile"`
}
