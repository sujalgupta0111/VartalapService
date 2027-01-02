package repository

import (
	"VartalapService/internal/model"
	"context"
	"errors"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrDuplicateEntry = errors.New("contact already exists")

type ContactStore interface {
	GetAllContacts(ctx context.Context, userID string) ([]model.Contact, error)
	GetContactByID(ctx context.Context, contactID uint) (*model.Contact, error)
	GetByUserAndContact(ctx context.Context, userID string, contactUserID string) (*model.Contact, error)
	ExistsByUserAndContact(ctx context.Context, userID string, contactUserID string) (bool, error)
	MarkStartTalking(ctx context.Context, contactID uint, userID string) (int64, error)
	SaveContact(ctx context.Context, contact *model.Contact) error
	SaveContacts(ctx context.Context, contacts []model.Contact) error
	SaveMutualContacts(ctx context.Context, forward []model.Contact, reverse []model.Contact) error
}

type ContactRepository struct {
	db *gorm.DB
}

func (r *ContactRepository) SaveContacts(ctx context.Context, contacts []model.Contact) error {
	//TODO implement me
	panic("implement me")
}

func NewContactRepository(db *gorm.DB) ContactStore {
	return &ContactRepository{db: db}
}

func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var mysqlErr *mysqlDriver.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return true
	}
	return false
}

// GetAllContacts fetches all contacts of a user ordered by newest first
func (r *ContactRepository) GetAllContacts(ctx context.Context, userID string) ([]model.Contact, error) {
	var contacts []model.Contact
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC, id DESC").
		Find(&contacts).Error
	if err != nil {
		return nil, err
	}
	return contacts, nil
}

// GetContactByID fetches a single contact record by its primary key ID.
func (r *ContactRepository) GetContactByID(ctx context.Context, contactID uint) (*model.Contact, error) {
	var contact model.Contact
	err := r.db.WithContext(ctx).
		Where("id = ?", contactID).
		First(&contact).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &contact, nil
}

// MarkStartTalking updates is_start_talking to true for the authenticated user's contact record only.
func (r *ContactRepository) MarkStartTalking(ctx context.Context, contactID uint, userID string) (int64, error) {
	result := r.db.WithContext(ctx).
		Model(&model.Contact{}).
		Where("id = ? AND user_id = ?", contactID, userID).
		Update("is_start_talking", true)
	return result.RowsAffected, result.Error
}

// GetByUserAndContact fetches the contact relationship owned by userID for contactUserID.
func (r *ContactRepository) GetByUserAndContact(ctx context.Context, userID string, contactUserID string) (*model.Contact, error) {
	var contact model.Contact
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND contact_user_id = ?", userID, contactUserID).
		First(&contact).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &contact, nil
}

// ExistsByUserAndContact checks if a contact relationship already exists
func (r *ContactRepository) ExistsByUserAndContact(ctx context.Context, userID string, contactUserID string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&model.Contact{}).
		Where("user_id = ? AND contact_user_id = ?", userID, contactUserID).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// SaveContact saves a single contact inside a database transaction
func (r *ContactRepository) SaveContact(ctx context.Context, contact *model.Contact) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.Contact{}).
			Where("user_id = ? AND contact_user_id = ?", contact.UserID, contact.ContactUserID).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrDuplicateEntry
		}
		if err := tx.Create(contact).Error; err != nil {
			if isDuplicateKeyError(err) {
				return ErrDuplicateEntry
			}
			return err
		}
		return nil
	})
}

// SaveMutualContacts saves forward contacts (failing on duplicates) and ensures
// reverse contacts exist (skipping any reverse entry that already exists) atomically.
func (r *ContactRepository) SaveMutualContacts(ctx context.Context, forward []model.Contact, reverse []model.Contact) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for i := range forward {
			var count int64
			if err := tx.Model(&model.Contact{}).
				Where("user_id = ? AND contact_user_id = ?", forward[i].UserID, forward[i].ContactUserID).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return ErrDuplicateEntry
			}
		}

		if len(forward) > 0 {
			if err := tx.Create(&forward).Error; err != nil {
				if isDuplicateKeyError(err) {
					return ErrDuplicateEntry
				}
				return err
			}
		}

		toCreateReverse := make([]model.Contact, 0, len(reverse))
		for i := range reverse {
			var count int64
			if err := tx.Model(&model.Contact{}).
				Where("user_id = ? AND contact_user_id = ?", reverse[i].UserID, reverse[i].ContactUserID).
				Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				toCreateReverse = append(toCreateReverse, reverse[i])
			}
		}

		if len(toCreateReverse) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&toCreateReverse).Error; err != nil {
				return err
			}
		}

		return nil
	})
}
