package handlers

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"milkrun-backend/models"
	"milkrun-backend/services"
	"milkrun-backend/utils"
)

type TripHandler struct {
	DB       *gorm.DB
	validate *validator.Validate
}

func NewTripHandler(db *gorm.DB) *TripHandler {
	return &TripHandler{DB: db, validate: validator.New()}
}

type tripStopInput struct {
	SupplierID        uint   `json:"supplier_id" validate:"required"`
	PalletTypeID      uint   `json:"pallet_type_id" validate:"required"`
	PalletPlanQty     *int   `json:"pallet_plan_qty" validate:"required,gte=0"`
	PalletDroppedQty  int    `json:"pallet_dropped_qty" validate:"gte=0"`
	PalletPickedUpQty int    `json:"pallet_picked_up_qty" validate:"gte=0"`
	SafetyStock       int    `json:"safety_stock" validate:"gte=0"`
	Remarks           string `json:"remarks" validate:"max=255"`
}
type tripInput struct {
	TripNumber  string          `json:"trip_number"` // optional; auto-generated kalau kosong
	RouteID     uint            `json:"route_id" validate:"required"`
	TripDate    string          `json:"trip_date" validate:"required"`
	CycleNumber int             `json:"cycle_number" validate:"required,gte=1"`
	Stops       []tripStopInput `json:"stops" validate:"required,min=1,dive"`
}

// List returns trips filtered by route and/or date range, with stops preloaded.
func (h *TripHandler) List(c *fiber.Ctx) error {
	query := h.DB.Model(&models.Trip{}).Preload("Route").Preload("TripStops.Supplier").Preload("TripStops.PalletType")

	if routeID := c.Query("route_id"); routeID != "" {
		query = query.Where("route_id = ?", routeID)
	}
	if from := c.Query("from"); from != "" {
		query = query.Where("trip_date >= ?", from)
	}
	if to := c.Query("to"); to != "" {
		query = query.Where("trip_date <= ?", to)
	}

	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	var total int64
	query.Count(&total)

	var trips []models.Trip
	if err := query.Offset((page - 1) * limit).Limit(limit).Order("trip_date DESC, cycle_number DESC").Find(&trips).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to fetch trips")
	}

	return utils.Success(c, fiber.StatusOK, "ok", fiber.Map{
		"items": trips, "page": page, "limit": limit, "total": total,
	})
}

func (h *TripHandler) Get(c *fiber.Ctx) error {
	id := c.Params("id")
	var trip models.Trip
	err := h.DB.Preload("Route").Preload("TripStops.Supplier").Preload("TripStops.PalletType").First(&trip, id).Error
	if err != nil {
		return utils.Error(c, fiber.StatusNotFound, "trip not found")
	}
	return utils.Success(c, fiber.StatusOK, "ok", trip)
}

// Create records a full trip execution (all stops at once) and immediately
// recalculates DailyStock for every supplier+palletType touched — this is
// what keeps the ledger always in sync with what actually happened in the field.
func (h *TripHandler) Create(c *fiber.Ctx) error {
	var input tripInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	tripDate, err := time.Parse("2006-01-02", input.TripDate)
	if err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "trip_date must be in YYYY-MM-DD format")
	}

	transporterID, _ := c.Locals("userID").(uint)

	const maxRetries = 5
	var trip models.Trip

	for attempt := 0; attempt < maxRetries; attempt++ {
		err = h.DB.Transaction(func(tx *gorm.DB) error {
			tripNumber := input.TripNumber
			if tripNumber == "" {
				generated, genErr := services.GenerateTripNumber(tx, tripDate)
				if genErr != nil {
					return genErr
				}
				tripNumber = generated
			}

			trip = models.Trip{
				TripNumber:    tripNumber,
				RouteID:       input.RouteID,
				TripDate:      tripDate,
				CycleNumber:   input.CycleNumber,
				TransporterID: &transporterID,
				Status:        "completed",
				CreatedBy:     &transporterID,
				UpdatedBy:     &transporterID,
			}
			if err := tx.Create(&trip).Error; err != nil {
				return err
			}
			for _, s := range input.Stops {
				stop := models.TripStop{
					TripID:            trip.ID,
					SupplierID:        s.SupplierID,
					PalletTypeID:      s.PalletTypeID,
					PalletPlanQty:     *s.PalletPlanQty,
					PalletDroppedQty:  s.PalletDroppedQty,
					PalletPickedUpQty: s.PalletPickedUpQty,
					SafetyStock:       s.SafetyStock,
					Remarks:           s.Remarks,
					CreatedBy:         &transporterID,
					UpdatedBy:         &transporterID,
				}
				if err := tx.Create(&stop).Error; err != nil {
					return err
				}
			}
			return nil
		})

		if err == nil {
			break
		}
		// Kalau nomor di-input manual & bentrok, atau errornya bukan soal duplicate key
		// (mis. unique route+date+cycle bentrok), jangan retry — langsung gagal.
		if input.TripNumber != "" || !isDuplicateKeyError(err) {
			break
		}
		// Auto-generated number-nya bentrok sama insert lain yang barengan — coba lagi.
	}
	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to create trip: "+err.Error())
	}

	type pair struct {
		SupplierID   uint
		PalletTypeID uint
	}
	seen := map[pair]bool{}
	for _, s := range input.Stops {
		p := pair{s.SupplierID, s.PalletTypeID}
		if seen[p] {
			continue
		}
		seen[p] = true
		if _, err := services.RecalculateDailyStock(h.DB, p.SupplierID, p.PalletTypeID, tripDate, &transporterID); err != nil {
			return utils.Error(c, fiber.StatusInternalServerError, "trip saved but daily stock recalculation failed: "+err.Error())
		}
	}

	h.DB.Preload("Route").Preload("TripStops.Supplier").Preload("TripStops.PalletType").First(&trip, trip.ID)
	return utils.Success(c, fiber.StatusCreated, "trip recorded", trip)
}

func (h *TripHandler) DownloadTemplate(c *fiber.Ctx) error {
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	headers := []string{
		"route_code",
		"trip_date",
		"cycle_number",
		"supplier_code",
		"pallet_code",
		"pallet_plan_qty",
		"safety_stock",
		"pallet_dropped_qty",
		"pallet_picked_up_qty",
		"remarks",
	}
	for idx, header := range headers {
		col, _ := excelize.ColumnNumberToName(idx + 1)
		f.SetCellValue(sheet, col+"1", header)
	}

	sampleRow := []interface{}{"RA01", "2026-08-20", 1, "SUP1", "1200", 10, 12, 0, 0, "Optional"}
	for idx, value := range sampleRow {
		col, _ := excelize.ColumnNumberToName(idx + 1)
		f.SetCellValue(sheet, col+"2", value)
	}

	buf := new(bytes.Buffer)
	if err := f.Write(buf); err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to generate template file")
	}

	c.Set(fiber.HeaderContentDisposition, `attachment; filename="trip-upload-template.xlsx"`)
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	return c.Status(fiber.StatusOK).SendStream(bytes.NewReader(buf.Bytes()), buf.Len())
}

func (h *TripHandler) BulkUpload(c *fiber.Ctx) error {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "file upload is required")
	}

	file, err := fileHeader.Open()
	if err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "unable to read uploaded file")
	}
	defer file.Close()

	buf := new(bytes.Buffer)
	if _, err := io.Copy(buf, file); err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to read file contents")
	}

	xl, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid Excel file")
	}

	sheets := xl.GetSheetList()
	if len(sheets) == 0 {
		return utils.Error(c, fiber.StatusBadRequest, "Excel file must contain at least one sheet")
	}

	sheet := sheets[0]
	rows, err := xl.GetRows(sheet)
	if err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "failed to read Excel rows")
	}
	if len(rows) < 2 {
		return utils.Error(c, fiber.StatusBadRequest, "Excel file must include a header row and at least one data row")
	}

	headers := make(map[string]int)
	for idx, cell := range rows[0] {
		headers[strings.TrimSpace(strings.ToLower(cell))] = idx
	}

	requiredColumns := []string{
		"route_code",
		"trip_date",
		"cycle_number",
		"supplier_code",
		"pallet_code",
		"pallet_plan_qty",
		"safety_stock",
	}

	errorsList := make([]string, 0)
	for _, column := range requiredColumns {
		if _, ok := headers[column]; !ok {
			errorsList = append(errorsList, fmt.Sprintf("missing required column '%s'", column))
		}
	}
	if _, ok := headers["pallet_dropped_qty"]; !ok {
		errorsList = append(errorsList, "missing required column 'pallet_dropped_qty'")
	}
	if _, ok := headers["pallet_picked_up_qty"]; !ok {
		errorsList = append(errorsList, "missing required column 'pallet_picked_up_qty'")
	}

	if len(errorsList) > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "validation failed", "errors": errorsList})
	}

	type fileRow struct {
		Row              int
		TripNumber       string
		RouteCode        string
		TripDate         string
		CycleNumber      int
		SupplierCode     string
		PalletCode       string
		PalletPlanQty    int
		PalletDroppedQty int
		PalletPickedUpQty int
		SafetyStock      int
		Remarks          string
	}

	rowsData := make([]fileRow, 0, len(rows)-1)
	for idx, row := range rows[1:] {
		line := idx + 2
		getCell := func(name string) string {
			pos, ok := headers[name]
			if !ok || pos >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[pos])
		}

		routeCode := getCell("route_code")
		tripDateRaw := getCell("trip_date")
		cycleRaw := getCell("cycle_number")
		supplierCode := getCell("supplier_code")
		palletCode := getCell("pallet_code")
		planQtyRaw := getCell("pallet_plan_qty")
		droppedRaw := getCell("pallet_dropped_qty")
		pickedUpRaw := getCell("pallet_picked_up_qty")
		safetyStockRaw := getCell("safety_stock")
		tripNumber := getCell("trip_number")
		remarks := getCell("remarks")

		if routeCode == "" && tripDateRaw == "" && cycleRaw == "" && supplierCode == "" && palletCode == "" && planQtyRaw == "" && droppedRaw == "" && pickedUpRaw == "" && safetyStockRaw == "" && tripNumber == "" && remarks == "" {
			continue
		}

		if routeCode == "" {
			errorsList = append(errorsList, fmt.Sprintf("row %d: route_code is required", line))
		}

		if tripDateRaw == "" {
			errorsList = append(errorsList, fmt.Sprintf("row %d: trip_date is required", line))
		}

		parsedDate, parseErr := time.Parse("2006-01-02", tripDateRaw)
		if parseErr != nil {
			parsedDate, parseErr = time.Parse("2006-01-02 15:04:05", tripDateRaw)
		}
		if parseErr != nil {
			errorsList = append(errorsList, fmt.Sprintf("row %d: trip_date must be YYYY-MM-DD", line))
		}

		if cycleRaw == "" {
			errorsList = append(errorsList, fmt.Sprintf("row %d: cycle_number is required", line))
		}
		cycleNumber, cycleErr := strconv.Atoi(cycleRaw)
		if cycleErr != nil || cycleNumber < 1 {
			errorsList = append(errorsList, fmt.Sprintf("row %d: cycle_number must be a positive integer", line))
		}

		if supplierCode == "" {
			errorsList = append(errorsList, fmt.Sprintf("row %d: supplier_code is required", line))
		}
		if palletCode == "" {
			errorsList = append(errorsList, fmt.Sprintf("row %d: pallet_code is required", line))
		}
		if planQtyRaw == "" {
			errorsList = append(errorsList, fmt.Sprintf("row %d: pallet_plan_qty is required", line))
		}
		planQty, planErr := strconv.Atoi(planQtyRaw)
		if planErr != nil || planQty < 0 {
			errorsList = append(errorsList, fmt.Sprintf("row %d: pallet_plan_qty must be a non-negative integer", line))
		}

		if safetyStockRaw == "" {
			errorsList = append(errorsList, fmt.Sprintf("row %d: safety_stock is required", line))
		}
		safetyStock, safetyErr := strconv.Atoi(safetyStockRaw)
		if safetyErr != nil || safetyStock < 0 {
			errorsList = append(errorsList, fmt.Sprintf("row %d: safety_stock must be a non-negative integer", line))
		}

		droppedQty := 0
		if droppedRaw != "" {
			droppedQty, err = strconv.Atoi(droppedRaw)
			if err != nil || droppedQty < 0 {
				errorsList = append(errorsList, fmt.Sprintf("row %d: pallet_dropped_qty must be a non-negative integer", line))
			}
		}

		pickedUpQty := 0
		if pickedUpRaw != "" {
			pickedUpQty, err = strconv.Atoi(pickedUpRaw)
			if err != nil || pickedUpQty < 0 {
				errorsList = append(errorsList, fmt.Sprintf("row %d: pallet_picked_up_qty must be a non-negative integer", line))
			}
		}

		if len(errorsList) > 0 {
			continue
		}

		rowsData = append(rowsData, fileRow{
			Row:              line,
			TripNumber:       tripNumber,
			RouteCode:        routeCode,
			TripDate:         parsedDate.Format("2006-01-02"),
			CycleNumber:      cycleNumber,
			SupplierCode:     supplierCode,
			PalletCode:       palletCode,
			PalletPlanQty:    planQty,
			PalletDroppedQty: droppedQty,
			PalletPickedUpQty: pickedUpQty,
			SafetyStock:      safetyStock,
			Remarks:          remarks,
		})
	}

	if len(errorsList) > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "validation failed", "errors": errorsList})
	}

	var routeList []models.Route
	var supplierList []models.Supplier
	var palletList []models.PalletType

	if err := h.DB.Where("is_active = ?", true).Find(&routeList).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to load routes")
	}
	if err := h.DB.Where("is_active = ?", true).Find(&supplierList).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to load suppliers")
	}
	if err := h.DB.Where("is_active = ?", true).Find(&palletList).Error; err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to load pallet types")
	}

	routesByCode := make(map[string]models.Route)
	for _, route := range routeList {
		routesByCode[strings.ToLower(route.Code)] = route
	}
	suppliersByCode := make(map[string]models.Supplier)
	for _, supplier := range supplierList {
		suppliersByCode[strings.ToLower(supplier.Code)] = supplier
	}
	palletsByCode := make(map[string]models.PalletType)
	for _, pallet := range palletList {
		palletsByCode[strings.ToLower(pallet.Code)] = pallet
	}

	for _, row := range rowsData {
		if _, ok := routesByCode[strings.ToLower(row.RouteCode)]; !ok {
			errorsList = append(errorsList, fmt.Sprintf("row %d: route_code '%s' not found", row.Row, row.RouteCode))
		}
		if _, ok := suppliersByCode[strings.ToLower(row.SupplierCode)]; !ok {
			errorsList = append(errorsList, fmt.Sprintf("row %d: supplier_code '%s' not found", row.Row, row.SupplierCode))
		}
		if _, ok := palletsByCode[strings.ToLower(row.PalletCode)]; !ok {
			errorsList = append(errorsList, fmt.Sprintf("row %d: pallet_code '%s' not found", row.Row, row.PalletCode))
		}
	}
	if len(errorsList) > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "validation failed", "errors": errorsList})
	}

	type groupedTrip struct {
		TripNumber  string
		RouteID     uint
		TripDate    string
		CycleNumber int
		Stops       []tripStopInput
	}

	groups := make(map[string]*groupedTrip)
	for _, row := range rowsData {
		route := routesByCode[strings.ToLower(row.RouteCode)]
		supplier := suppliersByCode[strings.ToLower(row.SupplierCode)]
		pallet := palletsByCode[strings.ToLower(row.PalletCode)]
		key := fmt.Sprintf("%s|%s|%d", strings.ToLower(row.RouteCode), row.TripDate, row.CycleNumber)

		if existing, ok := groups[key]; ok {
			if existing.TripNumber == "" && row.TripNumber != "" {
				existing.TripNumber = row.TripNumber
			} else if row.TripNumber != "" && row.TripNumber != existing.TripNumber {
				errorsList = append(errorsList, fmt.Sprintf("row %d: inconsistent trip_number for route/date/cycle", row.Row))
			}
			existing.Stops = append(existing.Stops, tripStopInput{
				SupplierID:        supplier.ID,
				PalletTypeID:      pallet.ID,
				PalletPlanQty:     &row.PalletPlanQty,
				PalletDroppedQty:  row.PalletDroppedQty,
				PalletPickedUpQty: row.PalletPickedUpQty,
				SafetyStock:       row.SafetyStock,
				Remarks:           row.Remarks,
			})
		} else {
			groups[key] = &groupedTrip{
				TripNumber:  row.TripNumber,
				RouteID:     route.ID,
				TripDate:    row.TripDate,
				CycleNumber: row.CycleNumber,
				Stops: []tripStopInput{
					{
						SupplierID:        supplier.ID,
						PalletTypeID:      pallet.ID,
						PalletPlanQty:     &row.PalletPlanQty,
						PalletDroppedQty:  row.PalletDroppedQty,
						PalletPickedUpQty: row.PalletPickedUpQty,
						SafetyStock:       row.SafetyStock,
						Remarks:           row.Remarks,
					},
				},
			}
		}
	}

	if len(errorsList) > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "validation failed", "errors": errorsList})
	}

	transporterID, _ := c.Locals("userID").(uint)
	affected := map[[2]uint]map[string]bool{}

	err = h.DB.Transaction(func(tx *gorm.DB) error {
		for _, group := range groups {
			tripDate, _ := time.Parse("2006-01-02", group.TripDate)
			tripNumber := group.TripNumber
			if tripNumber == "" {
				var genErr error
				tripNumber, genErr = services.GenerateTripNumber(tx, tripDate)
				if genErr != nil {
					return genErr
				}
			}

			trip := models.Trip{
				TripNumber:    tripNumber,
				RouteID:       group.RouteID,
				TripDate:      tripDate,
				CycleNumber:   group.CycleNumber,
				TransporterID: &transporterID,
				Status:        "completed",
				CreatedBy:     &transporterID,
				UpdatedBy:     &transporterID,
			}
			if err := tx.Create(&trip).Error; err != nil {
				return err
			}

			for _, s := range group.Stops {
				stop := models.TripStop{
					TripID:            trip.ID,
					SupplierID:        s.SupplierID,
					PalletTypeID:      s.PalletTypeID,
					PalletPlanQty:     *s.PalletPlanQty,
					PalletDroppedQty:  s.PalletDroppedQty,
					PalletPickedUpQty: s.PalletPickedUpQty,
					SafetyStock:       s.SafetyStock,
					Remarks:           s.Remarks,
					CreatedBy:         &transporterID,
					UpdatedBy:         &transporterID,
				}
				if err := tx.Create(&stop).Error; err != nil {
					return err
				}
				combo := [2]uint{s.SupplierID, s.PalletTypeID}
				if affected[combo] == nil {
					affected[combo] = map[string]bool{}
				}
				affected[combo][group.TripDate] = true
			}
		}

		for combo, dates := range affected {
			for dateStr := range dates {
				tripDate, parseErr := time.Parse("2006-01-02", dateStr)
				if parseErr != nil {
					return parseErr
				}
				if _, err := services.RecalculateDailyStock(tx, combo[0], combo[1], tripDate, &transporterID); err != nil {
					return err
				}
			}
		}
		return nil
	})

	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to bulk upload trips: "+err.Error())
	}

	return utils.Success(c, fiber.StatusCreated, "bulk upload successful", fiber.Map{"created_trips": len(groups)})
}

func (h *TripHandler) Update(c *fiber.Ctx) error {
	id := c.Params("id")

	// Fetch existing trip to get old data for recalculation
	var existingTrip models.Trip
	err := h.DB.Preload("TripStops").First(&existingTrip, id).Error
	if err != nil {
		return utils.Error(c, fiber.StatusNotFound, "trip not found")
	}

	var input tripInput
	if err := c.BodyParser(&input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "invalid request body")
	}
	if err := h.validate.Struct(input); err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "validation failed: "+err.Error())
	}

	tripDate, err := time.Parse("2006-01-02", input.TripDate)
	if err != nil {
		return utils.Error(c, fiber.StatusBadRequest, "trip_date must be in YYYY-MM-DD format")
	}

	transporterID, _ := c.Locals("userID").(uint)

	// Store old stops for recalculation
	type pair struct {
		SupplierID   uint
		PalletTypeID uint
	}
	oldAffected := map[pair]bool{}
	for _, s := range existingTrip.TripStops {
		p := pair{s.SupplierID, s.PalletTypeID}
		oldAffected[p] = true
	}
	oldDate := existingTrip.TripDate

	// Update trip and stops in transaction
	var updatedTrip models.Trip
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		// Update trip fields
		existingTrip.RouteID = input.RouteID
		existingTrip.TripDate = tripDate
		existingTrip.CycleNumber = input.CycleNumber
		existingTrip.TransporterID = &transporterID
		existingTrip.UpdatedBy = &transporterID

		if err := tx.Save(&existingTrip).Error; err != nil {
			return err
		}

		// Delete old trip stops
		if err := tx.Where("trip_id = ?", existingTrip.ID).Delete(&models.TripStop{}).Error; err != nil {
			return err
		}

		// Create new trip stops
		for _, s := range input.Stops {
			stop := models.TripStop{
				TripID:            existingTrip.ID,
				SupplierID:        s.SupplierID,
				PalletTypeID:      s.PalletTypeID,
				PalletPlanQty:     *s.PalletPlanQty,
				PalletDroppedQty:  s.PalletDroppedQty,
				PalletPickedUpQty: s.PalletPickedUpQty,
				SafetyStock:       s.SafetyStock,
				Remarks:           s.Remarks,
				CreatedBy:         &transporterID,
				UpdatedBy:         &transporterID,
			}
			if err := tx.Create(&stop).Error; err != nil {
				return err
			}
		}

		updatedTrip = existingTrip
		return nil
	})

	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to update trip: "+err.Error())
	}

	// Recalculate daily stock for old affected combinations (if date changed)
	if !oldDate.Equal(tripDate) {
		for p := range oldAffected {
			if _, err := services.RecalculateDailyStock(h.DB, p.SupplierID, p.PalletTypeID, oldDate, &transporterID); err != nil {
				// Log error but don't fail the request
				continue
			}
		}
	}

	// Recalculate daily stock for new affected combinations
	newAffected := map[pair]bool{}
	for _, s := range input.Stops {
		p := pair{s.SupplierID, s.PalletTypeID}
		if newAffected[p] {
			continue
		}
		newAffected[p] = true
		if _, err := services.RecalculateDailyStock(h.DB, p.SupplierID, p.PalletTypeID, tripDate, &transporterID); err != nil {
			return utils.Error(c, fiber.StatusInternalServerError, "trip updated but daily stock recalculation failed: "+err.Error())
		}
	}

	h.DB.Preload("Route").Preload("TripStops.Supplier").Preload("TripStops.PalletType").First(&updatedTrip, updatedTrip.ID)
	return utils.Success(c, fiber.StatusOK, "trip updated", updatedTrip)
}

func (h *TripHandler) Delete(c *fiber.Ctx) error {
	id := c.Params("id")

	// Fetch existing trip to get data for recalculation
	var existingTrip models.Trip
	err := h.DB.Preload("TripStops").First(&existingTrip, id).Error
	if err != nil {
		return utils.Error(c, fiber.StatusNotFound, "trip not found")
	}

	// Store affected combinations and date for recalculation
	type pair struct {
		SupplierID   uint
		PalletTypeID uint
	}
	affected := map[pair]bool{}
	for _, s := range existingTrip.TripStops {
		p := pair{s.SupplierID, s.PalletTypeID}
		affected[p] = true
	}
	tripDate := existingTrip.TripDate

	// Delete trip and its stops in transaction
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		// Delete trip stops first (foreign key constraint)
		if err := tx.Where("trip_id = ?", existingTrip.ID).Delete(&models.TripStop{}).Error; err != nil {
			return err
		}
		// Delete trip
		if err := tx.Delete(&existingTrip).Error; err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return utils.Error(c, fiber.StatusInternalServerError, "failed to delete trip: "+err.Error())
	}

	userID, _ := c.Locals("userID").(uint)
	// Recalculate daily stock for all affected combinations
	for p := range affected {
		if _, err := services.RecalculateDailyStock(h.DB, p.SupplierID, p.PalletTypeID, tripDate, &userID); err != nil {
			// Log error but don't fail the request since trip is already deleted
			continue
		}
	}

	return utils.Success(c, fiber.StatusOK, "trip deleted successfully", nil)
}

func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Violation of UNIQUE KEY constraint") ||
		strings.Contains(msg, "Violation of PRIMARY KEY constraint") ||
		strings.Contains(msg, "duplicate key")
}
