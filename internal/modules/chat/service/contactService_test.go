package service

import (
	"VartalapService/internal/dtos/request"
	"VartalapService/internal/dtos/response"
	"VartalapService/internal/model"
	"VartalapService/internal/modules/chat/repository"
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeContactRepo struct {
	contacts []model.Contact
	nextID   uint
}

func (f *fakeContactRepo) GetAllContacts(_ context.Context, userID string) ([]model.Contact, error) {
	out := make([]model.Contact, 0)
	for _, c := range f.contacts {
		if c.UserID == userID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeContactRepo) GetContactByID(_ context.Context, contactID uint) (*model.Contact, error) {
	for i := range f.contacts {
		if f.contacts[i].ID == contactID {
			copy := f.contacts[i]
			return &copy, nil
		}
	}
	return nil, nil
}

func (f *fakeContactRepo) MarkStartTalking(_ context.Context, contactID uint, userID string) (int64, error) {
	for i := range f.contacts {
		if f.contacts[i].ID == contactID && strings.EqualFold(f.contacts[i].UserID, userID) {
			if f.contacts[i].IsStartTalking {
				return 0, nil
			}
			f.contacts[i].IsStartTalking = true
			return 1, nil
		}
	}
	return 0, nil
}

func (f *fakeContactRepo) GetByUserAndContact(_ context.Context, userID string, contactUserID string) (*model.Contact, error) {
	for i := range f.contacts {
		if strings.EqualFold(f.contacts[i].UserID, userID) && strings.EqualFold(f.contacts[i].ContactUserID, contactUserID) {
			copy := f.contacts[i]
			return &copy, nil
		}
	}
	return nil, nil
}

func (f *fakeContactRepo) ExistsByUserAndContact(_ context.Context, userID string, contactUserID string) (bool, error) {
	for _, c := range f.contacts {
		if strings.EqualFold(c.UserID, userID) && strings.EqualFold(c.ContactUserID, contactUserID) {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeContactRepo) SaveContact(_ context.Context, contact *model.Contact) error {
	for _, c := range f.contacts {
		if strings.EqualFold(c.UserID, contact.UserID) && strings.EqualFold(c.ContactUserID, contact.ContactUserID) {
			return repository.ErrDuplicateEntry
		}
	}
	f.nextID++
	contact.ID = f.nextID
	f.contacts = append(f.contacts, *contact)
	return nil
}

func (f *fakeContactRepo) SaveContacts(_ context.Context, contacts []model.Contact) error {
	for i := range contacts {
		if err := f.SaveContact(context.Background(), &contacts[i]); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeContactRepo) SaveMutualContacts(_ context.Context, forward []model.Contact, reverse []model.Contact) error {
	for i := range forward {
		for _, c := range f.contacts {
			if strings.EqualFold(c.UserID, forward[i].UserID) && strings.EqualFold(c.ContactUserID, forward[i].ContactUserID) {
				return repository.ErrDuplicateEntry
			}
		}
	}
	for i := range forward {
		f.nextID++
		forward[i].ID = f.nextID
		f.contacts = append(f.contacts, forward[i])
	}
	for i := range reverse {
		exists := false
		for _, c := range f.contacts {
			if strings.EqualFold(c.UserID, reverse[i].UserID) && strings.EqualFold(c.ContactUserID, reverse[i].ContactUserID) {
				exists = true
				break
			}
		}
		if !exists {
			f.nextID++
			reverse[i].ID = f.nextID
			f.contacts = append(f.contacts, reverse[i])
		}
	}
	return nil
}

type fakeChatProfileRepo struct {
	profiles map[string]model.VartalapChatProfile
}

func (f *fakeChatProfileRepo) GetProfilesByUserIDs(_ context.Context, userIDs []string) ([]model.VartalapChatProfile, error) {
	out := make([]model.VartalapChatProfile, 0, len(userIDs))
	for _, id := range userIDs {
		if p, ok := f.profiles[strings.ToLower(id)]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *fakeChatProfileRepo) CreateMissingProfiles(_ context.Context, profiles []model.VartalapChatProfile) error {
	if f.profiles == nil {
		f.profiles = make(map[string]model.VartalapChatProfile)
	}
	for _, p := range profiles {
		key := strings.ToLower(p.UserID)
		if _, exists := f.profiles[key]; !exists {
			f.profiles[key] = p
		}
	}
	return nil
}

func (f *fakeChatProfileRepo) UpsertProfile(_ context.Context, profile *model.VartalapChatProfile) error {
	if f.profiles == nil {
		f.profiles = make(map[string]model.VartalapChatProfile)
	}
	key := strings.ToLower(profile.UserID)
	existing, exists := f.profiles[key]
	if !exists {
		profile.ID = uint(len(f.profiles) + 1)
		f.profiles[key] = *profile
		return nil
	}
	if profile.DisplayName != "" {
		existing.DisplayName = profile.DisplayName
	}
	if profile.FirstName != "" {
		existing.FirstName = profile.FirstName
	}
	if profile.LasrName != "" {
		existing.LasrName = profile.LasrName
	}
	if profile.About != "" {
		existing.About = profile.About
	}
	if profile.Thoughts != "" {
		existing.Thoughts = profile.Thoughts
	}
	if profile.ProfileURL != "" {
		existing.ProfileURL = profile.ProfileURL
	}
	if profile.Email != "" {
		existing.Email = profile.Email
	}
	if profile.Phone != "" {
		existing.Phone = profile.Phone
	}
	f.profiles[key] = existing
	*profile = existing
	return nil
}

type fakeUserLookup struct {
	users map[string]response.UserDetailsResponse
	calls int
	err   error
}

func (f *fakeUserLookup) GetUserDetails(_ context.Context, _ string, userIDs []string) ([]response.UserDetailsResponse, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	out := make([]response.UserDetailsResponse, 0, len(userIDs))
	for _, id := range userIDs {
		if u, ok := f.users[strings.ToLower(id)]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}

func (f *fakeUserLookup) GetUserByID(ctx context.Context, token string, userID string) (*response.UserDetailsResponse, error) {
	users, err := f.GetUserDetails(ctx, token, []string{userID})
	if err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, nil
	}
	return &users[0], nil
}

func newTestContactService(repo repository.ContactStore, profileRepo repository.ChatProfileStore, lookup userServiceLookup) *ContactService {
	return &ContactService{
		contactStore:         repo,
		chatprofileDb:        profileRepo,
		userServiceConnector: lookup,
	}
}

type userServiceLookup interface {
	GetUserDetails(ctx context.Context, token string, userIDs []string) ([]response.UserDetailsResponse, error)
	GetUserByID(ctx context.Context, token string, userID string) (*response.UserDetailsResponse, error)
}

func TestContactService(t *testing.T) {
	ownerID := "owner-1"
	bobID := "user-bob"
	carolID := "user-carol"

	lookup := &fakeUserLookup{
		users: map[string]response.UserDetailsResponse{
			ownerID: {
				ID:           ownerID,
				FirstName:    "Alice",
				LastName:     "Owner",
				Username:     "alice",
				Email:        "alice@example.com",
				Phone:        "8888888888",
				ProfileImage: "https://example.com/alice.png",
			},
			bobID: {
				ID:           bobID,
				FirstName:    "Bob",
				LastName:     "Builder",
				Username:     "bob",
				Email:        "bob@example.com",
				Phone:        "9999999999",
				ProfileImage: "https://example.com/bob.png",
			},
			carolID: {
				ID:           carolID,
				FirstName:    "Carol",
				LastName:     "Coder",
				Username:     "carol",
				Email:        "carol@example.com",
				Phone:        "7777777777",
				ProfileImage: "https://example.com/carol.png",
			},
		},
	}

	t.Run("prevents adding self as contact", func(t *testing.T) {
		svc := newTestContactService(&fakeContactRepo{}, &fakeChatProfileRepo{}, lookup)
		_, err := svc.SaveContact(context.Background(), ownerID, "Bearer tok", request.SaveContactRequest{
			ContactUserID: ownerID,
		})
		if !errors.Is(err, ErrSelfContact) {
			t.Fatalf("expected ErrSelfContact, got %v", err)
		}
	})

	t.Run("rejects nonexistent target user", func(t *testing.T) {
		svc := newTestContactService(&fakeContactRepo{}, &fakeChatProfileRepo{}, lookup)
		_, err := svc.SaveContact(context.Background(), ownerID, "Bearer tok", request.SaveContactRequest{
			ContactUserID: "missing-user",
		})
		if !errors.Is(err, ErrUserNotFound) {
			t.Fatalf("expected ErrUserNotFound, got %v", err)
		}
	})

	t.Run("saves mutual contacts, creates chat profiles, uses nickname when present, and blocks duplicate", func(t *testing.T) {
		repo := &fakeContactRepo{}
		profileRepo := &fakeChatProfileRepo{}
		svc := newTestContactService(repo, profileRepo, lookup)

		saved, err := svc.SaveContact(context.Background(), ownerID, "Bearer tok", request.SaveContactRequest{
			ContactUserID: bobID,
			Name:          "Spoofed Name",
			Email:         "spoofed@example.com",
			Nickname:      "Bobby",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if saved.UserID != ownerID || saved.ContactUserID != bobID {
			t.Fatalf("unexpected ownership/target: %+v", saved)
		}
		if saved.Name != "Bobby" || saved.Email != "bob@example.com" || saved.Phone != "9999999999" || saved.Username != "bob" {
			t.Fatalf("expected nickname + authoritative profile data, got %+v", saved)
		}

		// Verify reverse contact was also saved for bob -> owner and falls back to DisplayName (FirstName + LastName)
		bobContacts, err := svc.GetAllContacts(context.Background(), bobID, "Bearer tok")
		if err != nil {
			t.Fatalf("unexpected error fetching bob contacts: %v", err)
		}
		if len(bobContacts) != 1 || bobContacts[0].UserID != bobID || bobContacts[0].ContactUserID != ownerID {
			t.Fatalf("expected reverse contact for bob, got %+v", bobContacts)
		}
		if bobContacts[0].Name != "Alice Owner" || bobContacts[0].Email != "alice@example.com" || bobContacts[0].Phone != "8888888888" || bobContacts[0].Nickname != "" {
			t.Fatalf("unexpected reverse contact details: %+v", bobContacts[0])
		}

		_, err = svc.SaveContact(context.Background(), ownerID, "Bearer tok", request.SaveContactRequest{
			ContactUserID: bobID,
		})
		if !errors.Is(err, ErrDuplicateContact) {
			t.Fatalf("expected ErrDuplicateContact, got %v", err)
		}
	})

	t.Run("allows saving forward contact when reverse already exists without duplicating reverse", func(t *testing.T) {
		repo := &fakeContactRepo{
			contacts: []model.Contact{
				{ID: 1, UserID: bobID, ContactUserID: ownerID},
			},
			nextID: 1,
		}
		svc := newTestContactService(repo, &fakeChatProfileRepo{}, lookup)

		_, err := svc.SaveContact(context.Background(), ownerID, "Bearer tok", request.SaveContactRequest{
			ContactUserID: bobID,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(repo.contacts) != 2 {
			t.Fatalf("expected exactly 2 rows (forward + existing reverse), got %d: %+v", len(repo.contacts), repo.contacts)
		}
	})

	t.Run("SaveContacts saves both directions for every contact in list", func(t *testing.T) {
		repo := &fakeContactRepo{}
		profileRepo := &fakeChatProfileRepo{}
		svc := newTestContactService(repo, profileRepo, lookup)

		saved, err := svc.SaveContacts(context.Background(), ownerID, "Bearer tok", []request.SaveContactRequest{
			{ContactUserID: bobID, Nickname: "Bobby"},
			{ContactUserID: carolID},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(saved) != 2 {
			t.Fatalf("expected 2 forward contacts returned, got %d", len(saved))
		}
		if saved[0].Name != "Bobby" {
			t.Fatalf("expected nickname Bobby, got %q", saved[0].Name)
		}
		if saved[1].Name != "Carol Coder" {
			t.Fatalf("expected displayName Carol Coder, got %q", saved[1].Name)
		}
		if len(repo.contacts) != 4 {
			t.Fatalf("expected 4 total mutual contact rows, got %d: %+v", len(repo.contacts), repo.contacts)
		}
		for _, targetID := range []string{bobID, carolID} {
			exists, err := repo.ExistsByUserAndContact(context.Background(), targetID, ownerID)
			if err != nil || !exists {
				t.Fatalf("expected reverse contact %s -> %s to exist (err=%v)", targetID, ownerID, err)
			}
		}
	})

	t.Run("GetAllContacts loads name, email, phone from ChatProfile and prefers nickname over DisplayName", func(t *testing.T) {
		repo := &fakeContactRepo{
			contacts: []model.Contact{
				{ID: 1, UserID: ownerID, ContactUserID: bobID, Nickname: "Bestie"},
				{ID: 2, UserID: ownerID, ContactUserID: bobID, Nickname: "Dup Bob"},
				{ID: 3, UserID: ownerID, ContactUserID: carolID, Nickname: ""},
				{ID: 4, UserID: ownerID, ContactUserID: ownerID},
				{ID: 5, UserID: "other-owner", ContactUserID: "other-contact"},
			},
		}
		profileRepo := &fakeChatProfileRepo{
			profiles: map[string]model.VartalapChatProfile{
				bobID: {
					UserID:      bobID,
					DisplayName: "Bob Display",
					FirstName:   "Bob",
					LasrName:    "Builder",
					Email:       "bob.profile@example.com",
					Phone:       "1111111111",
					ProfileURL:  "https://example.com/bob-profile.png",
				},
				carolID: {
					UserID:     carolID,
					FirstName:  "Carol",
					LasrName:   "Profile",
					Email:      "carol.profile@example.com",
					Phone:      "2222222222",
					ProfileURL: "https://example.com/carol-profile.png",
				},
			},
		}
		svc := newTestContactService(repo, profileRepo, &fakeUserLookup{})

		contacts, err := svc.GetAllContacts(context.Background(), ownerID, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(contacts) != 2 {
			t.Fatalf("expected 2 unique contacts for owner, got %d: %+v", len(contacts), contacts)
		}

		// Bob has nickname -> Name must be nickname; email/phone/image come from ChatProfile
		if contacts[0].Name != "Bestie" || contacts[0].Email != "bob.profile@example.com" || contacts[0].Phone != "1111111111" || contacts[0].ProfileImage != "https://example.com/bob-profile.png" {
			t.Fatalf("unexpected bob contact: %+v", contacts[0])
		}
		// Carol has no nickname and blank DisplayName -> Name must fall back to FirstName + LasrName
		if contacts[1].Name != "Carol Profile" || contacts[1].Email != "carol.profile@example.com" || contacts[1].Phone != "2222222222" {
			t.Fatalf("unexpected carol contact: %+v", contacts[1])
		}
	})

	t.Run("GetAllContacts skips UserService when chat profiles are complete and enriches when profile image is missing", func(t *testing.T) {
		repo := &fakeContactRepo{
			contacts: []model.Contact{
				{ID: 1, UserID: ownerID, ContactUserID: bobID},
			},
		}
		completeProfiles := &fakeChatProfileRepo{
			profiles: map[string]model.VartalapChatProfile{
				bobID: {
					UserID:      bobID,
					DisplayName: "Bob Builder",
					Email:       "bob@example.com",
					ProfileURL:  "https://example.com/bob-complete.png",
				},
			},
		}
		spyLookup := &fakeUserLookup{users: lookup.users}
		svc := newTestContactService(repo, completeProfiles, spyLookup)

		contacts, err := svc.GetAllContacts(context.Background(), ownerID, "Bearer tok")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if spyLookup.calls != 0 {
			t.Fatalf("expected 0 UserService calls for complete chat profile, got %d", spyLookup.calls)
		}
		if contacts[0].ProfileImage != "https://example.com/bob-complete.png" {
			t.Fatalf("expected profileImage from ChatProfile, got %+v", contacts[0])
		}

		// Now remove ProfileURL from chat profile and confirm UserService fallback fills profileImage
		completeProfiles.profiles[bobID] = model.VartalapChatProfile{
			UserID:      bobID,
			DisplayName: "Bob Builder",
			Email:       "bob@example.com",
			ProfileURL:  "",
		}
		contacts, err = svc.GetAllContacts(context.Background(), ownerID, "Bearer tok")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if spyLookup.calls != 1 {
			t.Fatalf("expected 1 UserService call when ProfileURL is empty, got %d", spyLookup.calls)
		}
		if contacts[0].ProfileImage != "https://example.com/bob.png" {
			t.Fatalf("expected profileImage fallback from UserService, got %+v", contacts[0])
		}
	})

	t.Run("StartTalking marks authenticated user contact as started, validates ownership and profile, and is idempotent", func(t *testing.T) {
		repo := &fakeContactRepo{
			contacts: []model.Contact{
				{ID: 10, UserID: ownerID, ContactUserID: bobID, IsStartTalking: false},
				{ID: 11, UserID: carolID, ContactUserID: bobID, IsStartTalking: false},
				{ID: 12, UserID: ownerID, ContactUserID: "ghost-user", IsStartTalking: false},
			},
			nextID: 12,
		}
		profileRepo := &fakeChatProfileRepo{
			profiles: map[string]model.VartalapChatProfile{
				bobID: {
					UserID:      bobID,
					DisplayName: "Bob Builder",
					FirstName:   "Bob",
					LasrName:    "Builder",
					Email:       "bob@example.com",
					Phone:       "9999999999",
					ProfileURL:  "https://example.com/bob.png",
				},
			},
		}
		svc := newTestContactService(repo, profileRepo, lookup)

		// Success
		res, err := svc.StartTalking(context.Background(), ownerID, 10, "Bearer tok")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.ContactID != 10 || res.ContactUserID != bobID || !res.IsStartTalking {
			t.Fatalf("unexpected StartTalking response: %+v", res)
		}
		if res.Profile.Name != "Bob Builder" || res.Profile.ProfileImage != "https://example.com/bob.png" {
			t.Fatalf("unexpected StartTalking profile: %+v", res.Profile)
		}
		if !repo.contacts[0].IsStartTalking {
			t.Fatalf("expected IsStartTalking persisted as true on contact 10")
		}

		// Idempotent repeat call
		res2, err := svc.StartTalking(context.Background(), ownerID, 10, "Bearer tok")
		if err != nil || !res2.IsStartTalking {
			t.Fatalf("expected idempotent success, got res=%+v err=%v", res2, err)
		}

		// Not found
		if _, err := svc.StartTalking(context.Background(), ownerID, 999, "Bearer tok"); !errors.Is(err, ErrContactNotFound) {
			t.Fatalf("expected ErrContactNotFound, got %v", err)
		}

		// Wrong owner
		if _, err := svc.StartTalking(context.Background(), ownerID, 11, "Bearer tok"); !errors.Is(err, ErrContactForbidden) {
			t.Fatalf("expected ErrContactForbidden, got %v", err)
		}

		// Missing profile
		if _, err := svc.StartTalking(context.Background(), ownerID, 12, "Bearer tok"); !errors.Is(err, ErrContactProfileNotFound) {
			t.Fatalf("expected ErrContactProfileNotFound, got %v", err)
		}
	})
}
