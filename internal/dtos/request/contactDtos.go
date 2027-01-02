package request

type SaveContactRequest struct {
	ContactUserID string `json:"contactUserId" binding:"required"`
	Name          string `json:"name"`
	Nickname      string `json:"nickname"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
}
