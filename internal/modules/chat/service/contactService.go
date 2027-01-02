package service

import (
	"VartalapService/internal/connector/userService"
	"VartalapService/internal/dtos/request"
	"VartalapService/internal/dtos/response"
	"VartalapService/internal/model"
	"VartalapService/internal/modules/chat/repository"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
)

var (
	ErrSelfContact            = errors.New("cannot add yourself as a contact")
	ErrDuplicateContact       = errors.New("contact already exists")
	ErrUserNotFound           = errors.New("target user not found in user service")
	ErrInvalidContactInput    = errors.New("invalid contact input")
	ErrUserServiceFailure     = errors.New("failed to verify user with user service")
	ErrContactNotFound        = errors.New("contact not found")
	ErrContactForbidden       = errors.New("contact does not belong to authenticated user")
	ErrContactProfileNotFound = errors.New("contact profile not found")
)

type ContactService struct {
	contactStore         repository.ContactStore
	chatprofileDb        repository.ChatProfileStore
	userServiceConnector userService.UserLookup
}

func NewContactService(dependencies *MessageServiceDependencies) *ContactService {
	return &ContactService{
		contactStore:         dependencies.ContactRepository,
		chatprofileDb:        dependencies.ChatProfileRepository,
		userServiceConnector: dependencies.UserServiceConnector,
	}
}

func buildFullName(user *response.UserDetailsResponse, fallback string) string {
	if user != nil {
		fullName := strings.TrimSpace(strings.TrimSpace(user.FirstName) + " " + strings.TrimSpace(user.LastName))
		if fullName != "" {
			return fullName
		}
		if username := strings.TrimSpace(user.Username); username != "" {
			return username
		}
		if email := strings.TrimSpace(user.Email); email != "" {
			return email
		}
	}
	return strings.TrimSpace(fallback)
}

func buildChatProfileDisplayName(chatProfile *model.VartalapChatProfile) string {
	if chatProfile == nil {
		return ""
	}
	if displayName := strings.TrimSpace(chatProfile.DisplayName); displayName != "" {
		return displayName
	}
	return strings.TrimSpace(strings.TrimSpace(chatProfile.FirstName) + " " + strings.TrimSpace(chatProfile.LasrName))
}

func buildChatProfileFromUser(user *response.UserDetailsResponse) *model.VartalapChatProfile {
	if user == nil {
		return nil
	}
	firstName := strings.TrimSpace(user.FirstName)
	lastName := strings.TrimSpace(user.LastName)
	displayName := strings.TrimSpace(firstName + " " + lastName)
	if displayName == "" {
		displayName = buildFullName(user, user.ID)
	}
	return &model.VartalapChatProfile{
		UserID:      strings.TrimSpace(user.ID),
		DisplayName: displayName,
		FirstName:   firstName,
		LasrName:    lastName,
		ProfileURL:  strings.TrimSpace(user.ProfileImage),
		Email:       strings.TrimSpace(user.Email),
		Phone:       strings.TrimSpace(user.Phone),
	}
}

func toContactResponse(c model.Contact, chatProfile *model.VartalapChatProfile, userProfile *response.UserDetailsResponse) response.ContactResponse {
	nickname := strings.TrimSpace(c.Nickname)
	resp := response.ContactResponse{
		ID:             c.ID,
		UserID:         c.UserID,
		ContactUserID:  c.ContactUserID,
		Nickname:       nickname,
		IsStartTalking: c.IsStartTalking,
		CreatedAt:      c.CreatedAt,
		UpdatedAt:      c.UpdatedAt,
	}

	displayName := ""
	if chatProfile != nil {
		resp.FirstName = strings.TrimSpace(chatProfile.FirstName)
		resp.LastName = strings.TrimSpace(chatProfile.LasrName)
		resp.Email = strings.TrimSpace(chatProfile.Email)
		resp.Phone = strings.TrimSpace(chatProfile.Phone)
		resp.ProfileImage = strings.TrimSpace(chatProfile.ProfileURL)
		displayName = buildChatProfileDisplayName(chatProfile)
	}

	if userProfile != nil {
		resp.Username = strings.TrimSpace(userProfile.Username)
		if resp.FirstName == "" {
			resp.FirstName = strings.TrimSpace(userProfile.FirstName)
		}
		if resp.LastName == "" {
			resp.LastName = strings.TrimSpace(userProfile.LastName)
		}
		if resp.Email == "" {
			resp.Email = strings.TrimSpace(userProfile.Email)
		}
		if resp.Phone == "" {
			resp.Phone = strings.TrimSpace(userProfile.Phone)
		}
		if resp.ProfileImage == "" {
			resp.ProfileImage = strings.TrimSpace(userProfile.ProfileImage)
		}
		if displayName == "" {
			displayName = buildFullName(userProfile, "")
		}
	}

	if nickname != "" {
		resp.Name = nickname
	} else {
		resp.Name = displayName
	}

	return resp
}

func (s *ContactService) GetAllContacts(ctx context.Context, ownerUserID string, token string) ([]response.ContactResponse, error) {
	ownerUserID = strings.TrimSpace(ownerUserID)
	if ownerUserID == "" {
		return nil, fmt.Errorf("%w: userId is required", ErrInvalidContactInput)
	}

	contacts, err := s.contactStore.GetAllContacts(ctx, ownerUserID)
	if err != nil {
		return nil, err
	}

	// Deduplicate defensively by contactUserId and exclude self
	uniqueContacts := make([]model.Contact, 0, len(contacts))
	seen := make(map[string]struct{}, len(contacts))
	contactUserIDs := make([]string, 0, len(contacts))
	for _, c := range contacts {
		cid := strings.TrimSpace(c.ContactUserID)
		if cid == "" || strings.EqualFold(cid, ownerUserID) {
			continue
		}
		key := strings.ToLower(cid)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		uniqueContacts = append(uniqueContacts, c)
		contactUserIDs = append(contactUserIDs, cid)
	}

	chatProfilesByID := make(map[string]*model.VartalapChatProfile, len(contactUserIDs))
	if s.chatprofileDb != nil && len(contactUserIDs) > 0 {
		chatProfiles, err := s.chatprofileDb.GetProfilesByUserIDs(ctx, contactUserIDs)
		if err != nil {
			return nil, err
		}
		for i := range chatProfiles {
			id := strings.ToLower(strings.TrimSpace(chatProfiles[i].UserID))
			if id != "" {
				chatProfilesByID[id] = &chatProfiles[i]
			}
		}
	}

	// Only fetch from UserService for contacts missing profile data or profile image URL
	missingProfileIDs := make([]string, 0, len(contactUserIDs))
	for _, cid := range contactUserIDs {
		cp := chatProfilesByID[strings.ToLower(cid)]
		if cp == nil ||
			strings.TrimSpace(cp.ProfileURL) == "" ||
			buildChatProfileDisplayName(cp) == "" ||
			strings.TrimSpace(cp.Email) == "" {
			missingProfileIDs = append(missingProfileIDs, cid)
		}
	}

	userProfilesByID := make(map[string]*response.UserDetailsResponse, len(missingProfileIDs))
	if s.userServiceConnector != nil && len(missingProfileIDs) > 0 && strings.TrimSpace(token) != "" {
		profiles, err := s.userServiceConnector.GetUserDetails(ctx, token, missingProfileIDs)
		if err != nil {
			log.Printf("Warning: failed to enrich contacts from UserService for user %s: %v", ownerUserID, err)
		} else {
			for i := range profiles {
				id := strings.ToLower(strings.TrimSpace(profiles[i].ID))
				if id != "" {
					userProfilesByID[id] = &profiles[i]
				}
			}
		}
	}

	results := make([]response.ContactResponse, 0, len(uniqueContacts))
	for _, c := range uniqueContacts {
		key := strings.ToLower(strings.TrimSpace(c.ContactUserID))
		results = append(results, toContactResponse(c, chatProfilesByID[key], userProfilesByID[key]))
	}
	return results, nil
}

func (s *ContactService) StartTalking(ctx context.Context, ownerUserID string, contactID uint, token string) (*response.StartTalkingResponse, error) {
	ownerUserID = strings.TrimSpace(ownerUserID)
	if ownerUserID == "" {
		return nil, fmt.Errorf("%w: userId is required", ErrInvalidContactInput)
	}
	if contactID == 0 {
		return nil, fmt.Errorf("%w: valid contactId is required", ErrInvalidContactInput)
	}

	contact, err := s.contactStore.GetContactByID(ctx, contactID)
	if err != nil {
		return nil, err
	}
	if contact == nil {
		return nil, ErrContactNotFound
	}
	if !strings.EqualFold(strings.TrimSpace(contact.UserID), ownerUserID) {
		return nil, ErrContactForbidden
	}

	contactUserID := strings.TrimSpace(contact.ContactUserID)
	if contactUserID == "" || strings.EqualFold(contactUserID, ownerUserID) {
		return nil, fmt.Errorf("%w: invalid contact target", ErrInvalidContactInput)
	}

	var chatProfile *model.VartalapChatProfile
	if s.chatprofileDb != nil {
		profiles, err := s.chatprofileDb.GetProfilesByUserIDs(ctx, []string{contactUserID})
		if err != nil {
			return nil, err
		}
		if len(profiles) > 0 {
			chatProfile = &profiles[0]
		}
	}

	var userProfile *response.UserDetailsResponse
	needsUserLookup := chatProfile == nil ||
		strings.TrimSpace(chatProfile.ProfileURL) == "" ||
		buildChatProfileDisplayName(chatProfile) == ""
	if needsUserLookup && s.userServiceConnector != nil && strings.TrimSpace(token) != "" {
		fetched, err := s.userServiceConnector.GetUserByID(ctx, token, contactUserID)
		if err != nil {
			if chatProfile == nil {
				return nil, fmt.Errorf("%w: %v", ErrUserServiceFailure, err)
			}
			log.Printf("Warning: failed to enrich contact profile %s from UserService: %v", contactUserID, err)
		} else {
			userProfile = fetched
		}
	}

	if chatProfile == nil && userProfile == nil {
		return nil, ErrContactProfileNotFound
	}

	if chatProfile == nil && userProfile != nil && s.chatprofileDb != nil {
		if cp := buildChatProfileFromUser(userProfile); cp != nil {
			if err := s.chatprofileDb.CreateMissingProfiles(ctx, []model.VartalapChatProfile{*cp}); err != nil {
				log.Printf("Warning: failed to create missing chat profile for %s: %v", contactUserID, err)
			}
			chatProfile = cp
		}
	}

	if !contact.IsStartTalking {
		if _, err := s.contactStore.MarkStartTalking(ctx, contact.ID, ownerUserID); err != nil {
			return nil, err
		}
		contact.IsStartTalking = true
	}

	contactResp := toContactResponse(*contact, chatProfile, userProfile)
	return &response.StartTalkingResponse{
		ContactID:      contact.ID,
		ContactUserID:  contactUserID,
		IsStartTalking: true,
		Profile: response.ContactProfileSummary{
			Name:         contactResp.Name,
			FirstName:    contactResp.FirstName,
			LastName:     contactResp.LastName,
			Username:     contactResp.Username,
			Email:        contactResp.Email,
			Phone:        contactResp.Phone,
			ProfileImage: contactResp.ProfileImage,
		},
	}, nil
}

func (s *ContactService) SaveContact(ctx context.Context, ownerUserID string, token string, req request.SaveContactRequest) (*response.ContactResponse, error) {
	ownerUserID = strings.TrimSpace(ownerUserID)
	targetUserID := strings.TrimSpace(req.ContactUserID)
	if ownerUserID == "" || targetUserID == "" {
		return nil, fmt.Errorf("%w: contactUserId is required", ErrInvalidContactInput)
	}

	if strings.EqualFold(ownerUserID, targetUserID) {
		return nil, ErrSelfContact
	}

	exists, err := s.contactStore.ExistsByUserAndContact(ctx, ownerUserID, targetUserID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrDuplicateContact
	}

	if s.userServiceConnector == nil {
		return nil, fmt.Errorf("%w: user service connector is not configured", ErrUserServiceFailure)
	}

	profiles, err := s.userServiceConnector.GetUserDetails(ctx, token, []string{ownerUserID, targetUserID})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUserServiceFailure, err)
	}

	profilesByID := make(map[string]*response.UserDetailsResponse, len(profiles))
	for i := range profiles {
		profilesByID[strings.ToLower(strings.TrimSpace(profiles[i].ID))] = &profiles[i]
	}

	verifiedUser := profilesByID[strings.ToLower(targetUserID)]
	if verifiedUser == nil {
		return nil, ErrUserNotFound
	}
	verifiedOwner := profilesByID[strings.ToLower(ownerUserID)]

	canonicalID := strings.TrimSpace(verifiedUser.ID)
	if strings.EqualFold(ownerUserID, canonicalID) {
		return nil, ErrSelfContact
	}

	forward := []model.Contact{
		{
			UserID:        ownerUserID,
			ContactUserID: canonicalID,
			Nickname:      strings.TrimSpace(req.Nickname),
		},
	}
	reverse := []model.Contact{
		{
			UserID:        canonicalID,
			ContactUserID: ownerUserID,
		},
	}

	if err := s.contactStore.SaveMutualContacts(ctx, forward, reverse); err != nil {
		if errors.Is(err, repository.ErrDuplicateEntry) {
			return nil, ErrDuplicateContact
		}
		return nil, err
	}

	targetChatProfile := buildChatProfileFromUser(verifiedUser)
	if s.chatprofileDb != nil {
		chatProfiles := make([]model.VartalapChatProfile, 0, 2)
		if targetChatProfile != nil {
			chatProfiles = append(chatProfiles, *targetChatProfile)
		}
		if ownerChatProfile := buildChatProfileFromUser(verifiedOwner); ownerChatProfile != nil {
			chatProfiles = append(chatProfiles, *ownerChatProfile)
		}
		if err := s.chatprofileDb.CreateMissingProfiles(ctx, chatProfiles); err != nil {
			log.Printf("Warning: failed to create chat profiles for %s/%s: %v", ownerUserID, canonicalID, err)
		}
	}

	resp := toContactResponse(forward[0], targetChatProfile, verifiedUser)
	return &resp, nil
}

func (s *ContactService) SaveContacts(ctx context.Context, ownerUserID string, token string, reqs []request.SaveContactRequest) ([]response.ContactResponse, error) {
	ownerUserID = strings.TrimSpace(ownerUserID)
	if ownerUserID == "" {
		return nil, fmt.Errorf("%w: userId is required", ErrInvalidContactInput)
	}
	if len(reqs) == 0 {
		return nil, fmt.Errorf("%w: at least one contact is required", ErrInvalidContactInput)
	}

	if s.userServiceConnector == nil {
		return nil, fmt.Errorf("%w: user service connector is not configured", ErrUserServiceFailure)
	}

	seen := make(map[string]struct{}, len(reqs))
	targetIDs := make([]string, 0, len(reqs))
	cleanedReqs := make([]request.SaveContactRequest, 0, len(reqs))

	for i, req := range reqs {
		targetID := strings.TrimSpace(req.ContactUserID)
		if targetID == "" {
			return nil, fmt.Errorf("%w: contactUserId is required at index %d", ErrInvalidContactInput, i)
		}
		if strings.EqualFold(ownerUserID, targetID) {
			return nil, ErrSelfContact
		}
		key := strings.ToLower(targetID)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		targetIDs = append(targetIDs, targetID)
		req.ContactUserID = targetID
		req.Nickname = strings.TrimSpace(req.Nickname)
		cleanedReqs = append(cleanedReqs, req)
	}

	lookupIDs := make([]string, 0, len(targetIDs)+1)
	lookupIDs = append(lookupIDs, ownerUserID)
	lookupIDs = append(lookupIDs, targetIDs...)

	profiles, err := s.userServiceConnector.GetUserDetails(ctx, token, lookupIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUserServiceFailure, err)
	}

	profilesByID := make(map[string]*response.UserDetailsResponse, len(profiles))
	for i := range profiles {
		profilesByID[strings.ToLower(strings.TrimSpace(profiles[i].ID))] = &profiles[i]
	}

	verifiedOwner := profilesByID[strings.ToLower(ownerUserID)]

	contacts := make([]model.Contact, 0, len(cleanedReqs))
	reverseContacts := make([]model.Contact, 0, len(cleanedReqs))
	verifiedProfiles := make([]*response.UserDetailsResponse, 0, len(cleanedReqs))
	targetChatProfiles := make([]*model.VartalapChatProfile, 0, len(cleanedReqs))
	chatProfilesToCreate := make([]model.VartalapChatProfile, 0, len(cleanedReqs)+1)
	if ownerChatProfile := buildChatProfileFromUser(verifiedOwner); ownerChatProfile != nil {
		chatProfilesToCreate = append(chatProfilesToCreate, *ownerChatProfile)
	}

	for _, req := range cleanedReqs {
		verifiedUser := profilesByID[strings.ToLower(req.ContactUserID)]
		if verifiedUser == nil {
			return nil, fmt.Errorf("%w: %s", ErrUserNotFound, req.ContactUserID)
		}
		canonicalID := strings.TrimSpace(verifiedUser.ID)
		if strings.EqualFold(ownerUserID, canonicalID) {
			return nil, ErrSelfContact
		}

		contacts = append(contacts, model.Contact{
			UserID:        ownerUserID,
			ContactUserID: canonicalID,
			Nickname:      req.Nickname,
		})
		reverseContacts = append(reverseContacts, model.Contact{
			UserID:        canonicalID,
			ContactUserID: ownerUserID,
		})
		verifiedProfiles = append(verifiedProfiles, verifiedUser)

		cp := buildChatProfileFromUser(verifiedUser)
		targetChatProfiles = append(targetChatProfiles, cp)
		if cp != nil {
			chatProfilesToCreate = append(chatProfilesToCreate, *cp)
		}
	}

	if err := s.contactStore.SaveMutualContacts(ctx, contacts, reverseContacts); err != nil {
		if errors.Is(err, repository.ErrDuplicateEntry) {
			return nil, ErrDuplicateContact
		}
		return nil, err
	}

	if s.chatprofileDb != nil && len(chatProfilesToCreate) > 0 {
		if err := s.chatprofileDb.CreateMissingProfiles(ctx, chatProfilesToCreate); err != nil {
			log.Printf("Warning: failed to create chat profiles for user %s: %v", ownerUserID, err)
		}
	}

	responses := make([]response.ContactResponse, 0, len(contacts))
	for i := range contacts {
		responses = append(responses, toContactResponse(contacts[i], targetChatProfiles[i], verifiedProfiles[i]))
	}
	return responses, nil
}
