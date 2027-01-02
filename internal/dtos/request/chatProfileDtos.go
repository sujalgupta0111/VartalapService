package request

type SaveChatProfileRequest struct {
	DisplayName string `json:"displayName"`
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
	About       string `json:"about"`
	Thoughts    string `json:"thoughts"`
	ProfileURL  string `json:"profileUrl"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
}
