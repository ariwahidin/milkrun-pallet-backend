package models

import "time"

type User struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Username  string    `gorm:"size:50;uniqueIndex;not null" json:"username"`
	Password  string    `gorm:"size:255;not null" json:"-"`
	FullName  string    `gorm:"size:100" json:"full_name"`
	Role      string    `gorm:"size:20;not null;default:'driver'" json:"role"` // admin | driver
	IsActive  bool      `gorm:"default:true" json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedBy *uint     `gorm:"index" json:"created_by,omitempty"`
	UpdatedBy *uint     `gorm:"index" json:"updated_by,omitempty"`
}

type RefreshToken struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"not null;index" json:"user_id"`
	TokenHash string    `gorm:"size:255;not null;index" json:"-"`
	ExpiresAt time.Time `gorm:"not null" json:"expires_at"`
	Revoked   bool      `gorm:"default:false" json:"revoked"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy *uint     `gorm:"index" json:"created_by,omitempty"`
	UpdatedBy *uint     `gorm:"index" json:"updated_by,omitempty"`

	User User `gorm:"foreignKey:UserID" json:"-"`
}
