package services

import (
	"time"

	"gorm.io/gorm"

	"milkrun-backend/models"
)

// RecalculateDailyStock rebuilds the DailyStock row for one
// supplier + pallet type + date from scratch:
//  1. opening stock = previous day's closing stock (0 if no prior record)
//  2. sum all TripStop movements for that exact date
//  3. closing = opening + dropped - picked up
//  4. balance = closing - forecast (forecast is preserved if a row already existed)
//  5. status  = NG when closing < forecast, else OK
//
// NOTE (scope/limitation): this only recalculates the given date. If a
// backdated Trip is entered, subsequent days' opening stock will be stale
// until they're recalculated too. For the current scope (no backdating in
// normal operation) that's acceptable — a cascading recalculation job can
// be added later if backdated entries become common.
func RecalculateDailyStock(db *gorm.DB, supplierID, palletTypeID uint, date time.Time, userID *uint) (*models.DailyStock, error) {
	date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)

	var opening int
	var prev models.DailyStock
	err := db.Where("supplier_id = ? AND pallet_type_id = ? AND stock_date < ?", supplierID, palletTypeID, date).
		Order("stock_date DESC").
		First(&prev).Error
	if err == nil {
		opening = prev.ClosingStock
	} else if err != gorm.ErrRecordNotFound {
		return nil, err
	}

	var totals struct {
		Dropped  int
		PickedUp int
	}
	err = db.Model(&models.TripStop{}).
		Joins("JOIN trips ON trips.id = trip_stops.trip_id").
		Where("trip_stops.supplier_id = ? AND trip_stops.pallet_type_id = ? AND trips.trip_date = ?", supplierID, palletTypeID, date).
		Select("COALESCE(SUM(pallet_dropped_qty),0) as dropped, COALESCE(SUM(pallet_picked_up_qty),0) as picked_up").
		Scan(&totals).Error
	if err != nil {
		return nil, err
	}

	closing := opening + totals.Dropped - totals.PickedUp

	var record models.DailyStock
	err = db.Where("supplier_id = ? AND pallet_type_id = ? AND stock_date = ?", supplierID, palletTypeID, date).
		First(&record).Error

	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}

	var supplier models.Supplier
	if err := db.First(&supplier, supplierID).Error; err != nil {
		return nil, err
	}

	record.SupplierID = supplierID
	record.PalletTypeID = palletTypeID
	record.StockDate = date
	record.OpeningStock = opening
	record.ClosingStock = closing
	record.SafetyStock = supplier.SafetyStock
	record.Balance = closing - record.ForecastQty
	record.Status = "OK"
	if closing < record.ForecastQty {
		record.Status = "NG"
	}
	if record.ID == 0 {
		if userID != nil {
			record.CreatedBy = userID
		}
	}
	if userID != nil {
		record.UpdatedBy = userID
	}

	if record.ID == 0 {
		if err := db.Create(&record).Error; err != nil {
			return nil, err
		}
	} else {
		if err := db.Save(&record).Error; err != nil {
			return nil, err
		}
	}

	return &record, nil
}

// SetForecast updates ForecastQty for a given date and recalculates
// Balance/Status accordingly, creating the row if it doesn't exist yet.
func SetForecast(db *gorm.DB, supplierID, palletTypeID uint, date time.Time, forecastQty int, userID *uint) (*models.DailyStock, error) {
	date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)

	var record models.DailyStock
	err := db.Where("supplier_id = ? AND pallet_type_id = ? AND stock_date = ?", supplierID, palletTypeID, date).
		First(&record).Error

	if err == gorm.ErrRecordNotFound {
		record = models.DailyStock{
			SupplierID:   supplierID,
			PalletTypeID: palletTypeID,
			StockDate:    date,
		}
	} else if err != nil {
		return nil, err
	}

	record.ForecastQty = forecastQty
	record.Balance = record.ClosingStock - forecastQty
	record.Status = "OK"
	if record.ClosingStock < forecastQty {
		record.Status = "NG"
	}
	if record.ID == 0 {
		if userID != nil {
			record.CreatedBy = userID
		}
	}
	if userID != nil {
		record.UpdatedBy = userID
	}

	if record.ID == 0 {
		if err := db.Create(&record).Error; err != nil {
			return nil, err
		}
	} else {
		if err := db.Save(&record).Error; err != nil {
			return nil, err
		}
	}

	return &record, nil
}
