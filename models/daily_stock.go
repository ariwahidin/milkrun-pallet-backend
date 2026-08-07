package models

import "time"

// DailyStock is the daily ledger per Supplier + PalletType.
// It is derived/recomputed from TripStop movements, plus a manually
// entered ForecastQty. This is the model that replaces the Excel sheet.
type DailyStock struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	SupplierID   uint      `gorm:"not null;index:idx_daily_stock_unique,unique" json:"supplier_id"`
	PalletTypeID uint      `gorm:"not null;index:idx_daily_stock_unique,unique" json:"pallet_type_id"`
	StockDate    time.Time `gorm:"type:date;not null;index:idx_daily_stock_unique,unique" json:"stock_date"`

	OpeningStock int    `gorm:"not null;default:0" json:"opening_stock"`     // stock awal — carried over from previous day's closing
	ClosingStock int    `gorm:"not null;default:0" json:"closing_stock"`     // stock akhir = opening + dropped - picked up
	ForecastQty  int    `gorm:"not null;default:0" json:"forecast_qty"`      // forecast D-1, manual input
	SafetyStock  int    `gorm:"not null;default:0" json:"safety_stock"`      // reference value, from Supplier master at time of calc
	Balance      int    `gorm:"not null;default:0" json:"balance"`           // closing - forecast
	Status       string `gorm:"size:10;not null;default:'OK'" json:"status"` // OK | NG — NG when closing < forecast
	Remarks      string `gorm:"size:255" json:"remarks"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedBy *uint     `gorm:"index" json:"created_by,omitempty"`
	UpdatedBy *uint     `gorm:"index" json:"updated_by,omitempty"`

	Supplier   Supplier   `gorm:"foreignKey:SupplierID" json:"supplier,omitempty"`
	PalletType PalletType `gorm:"foreignKey:PalletTypeID" json:"pallet_type,omitempty"`
}
