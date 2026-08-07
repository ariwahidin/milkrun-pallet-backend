package models

import "time"

// Route is the fixed path definition (e.g. "RA14") — which suppliers
// get visited and in what order. This rarely changes.
type Route struct {
	ID         uint        `gorm:"primaryKey" json:"id"`
	Code       string      `gorm:"size:50;uniqueIndex;not null" json:"code"`
	Name       string      `gorm:"size:150" json:"name"`
	IsActive   bool        `gorm:"default:true" json:"is_active"`
	RouteStops []RouteStop `gorm:"foreignKey:RouteID" json:"route_stops,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
	CreatedBy  *uint       `gorm:"index" json:"created_by,omitempty"`
	UpdatedBy  *uint       `gorm:"index" json:"updated_by,omitempty"`
}

// RouteStop is the junction between a Route and the Suppliers it visits.
type RouteStop struct {
	ID            uint  `gorm:"primaryKey" json:"id"`
	RouteID       uint  `gorm:"not null;index" json:"route_id"`
	SupplierID    uint  `gorm:"not null;index" json:"supplier_id"`
	SequenceOrder int   `gorm:"not null" json:"sequence_order"`
	CreatedBy     *uint `gorm:"index" json:"created_by,omitempty"`
	UpdatedBy     *uint `gorm:"index" json:"updated_by,omitempty"`

	Route    Route    `gorm:"foreignKey:RouteID" json:"-"`
	Supplier Supplier `gorm:"foreignKey:SupplierID" json:"supplier,omitempty"`
}
