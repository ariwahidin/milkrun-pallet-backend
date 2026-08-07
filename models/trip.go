package models

import "time"

// Trip is one real-world execution of a Route on a given date.
// CycleNumber distinguishes multiple runs of the same route on the same day.
type Trip struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	TripNumber    string    `gorm:"size:30;not null;uniqueIndex" json:"trip_number"`
	RouteID       uint      `gorm:"not null;index:idx_trip_route_date_cycle,unique" json:"route_id"`
	TripDate      time.Time `gorm:"type:date;not null;index:idx_trip_route_date_cycle,unique" json:"trip_date"`
	CycleNumber   int       `gorm:"not null;default:1;index:idx_trip_route_date_cycle,unique" json:"cycle_number"`
	TransporterID *uint     `gorm:"index" json:"transporter_id"`
	Status        string    `gorm:"size:20;not null;default:'in_progress'" json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	CreatedBy     *uint     `gorm:"index" json:"created_by,omitempty"`
	UpdatedBy     *uint     `gorm:"index" json:"updated_by,omitempty"`

	Route     Route      `gorm:"foreignKey:RouteID" json:"route,omitempty"`
	TripStops []TripStop `gorm:"foreignKey:TripID" json:"trip_stops,omitempty"`
}

// TripStop is the pallet movement recorded at one supplier during a Trip.
type TripStop struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	TripID            uint      `gorm:"not null;index" json:"trip_id"`
	SupplierID        uint      `gorm:"not null;index" json:"supplier_id"`
	PalletTypeID      uint      `gorm:"not null;index" json:"pallet_type_id"`
	PalletPlanQty     int       `json:"pallet_plan_qty" gorm:"not null"`
	PalletDroppedQty  int       `gorm:"not null;default:0" json:"pallet_dropped_qty"`   // empty masuk
	PalletPickedUpQty int       `gorm:"not null;default:0" json:"pallet_picked_up_qty"` // empty keluar
	SafetyStock       int       `gorm:"not null;default:0" json:"safety_stock"`
	Remarks           string    `gorm:"size:255" json:"remarks"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	CreatedBy         *uint     `gorm:"index" json:"created_by,omitempty"`
	UpdatedBy         *uint     `gorm:"index" json:"updated_by,omitempty"`

	Trip       Trip       `gorm:"foreignKey:TripID" json:"-"`
	Supplier   Supplier   `gorm:"foreignKey:SupplierID" json:"supplier,omitempty"`
	PalletType PalletType `gorm:"foreignKey:PalletTypeID" json:"pallet_type,omitempty"`
}
