package services

import (
	"fmt"
	"time"

	"gorm.io/gorm"

	"milkrun-backend/models"
)

// GenerateTripNumber returns the next trip number for the month of forDate,
// formatted as TRIP-YYYYMM-NNN. The sequence resets every calendar month.
// Must be called with a *gorm.DB bound to the same transaction that inserts
// the Trip — the caller is responsible for retrying on a duplicate-key error
// (see isDuplicateKeyError in trip.go) since this alone doesn't lock rows.
func GenerateTripNumber(tx *gorm.DB, forDate time.Time) (string, error) {
	prefix := fmt.Sprintf("TRIP-%s-", forDate.Format("200601"))

	var lastNumber string
	if err := tx.Model(&models.Trip{}).
		Where("trip_number LIKE ?", prefix+"%").
		Order("trip_number DESC").
		Limit(1).
		Pluck("trip_number", &lastNumber).Error; err != nil {
		return "", err
	}

	seq := 1
	if lastNumber != "" {
		var lastSeq int
		fmt.Sscanf(lastNumber[len(prefix):], "%d", &lastSeq)
		seq = lastSeq + 1
	}

	return fmt.Sprintf("%s%03d", prefix, seq), nil
}
