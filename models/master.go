package models

import "time"

type Supplier struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Code        string    `gorm:"size:50;uniqueIndex;not null" json:"code"`
	Name        string    `gorm:"size:150;not null" json:"name"`
	SafetyStock int       `gorm:"not null;default:0" json:"safety_stock"` // default safety stock per supplier (per-pallet-type override lives in DailyStock)
	IsActive    bool      `gorm:"default:true" json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	CreatedBy   *uint     `gorm:"index" json:"created_by,omitempty"`
	UpdatedBy   *uint     `gorm:"index" json:"updated_by,omitempty"`
}

type PalletType struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Code      string    `gorm:"size:50;uniqueIndex;not null" json:"code"` // e.g. "1200"
	Name      string    `gorm:"size:100" json:"name"`
	IsActive  bool      `gorm:"default:true" json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedBy *uint     `gorm:"index" json:"created_by,omitempty"`
	UpdatedBy *uint     `gorm:"index" json:"updated_by,omitempty"`
}
