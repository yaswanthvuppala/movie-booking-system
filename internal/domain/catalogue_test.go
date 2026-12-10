package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCreateShowRequest_PricingValidationAndResolution(t *testing.T) {
	start := time.Now().Add(time.Hour)
	end := start.Add(2 * time.Hour)
	reg, prem, rec := 200.0, 350.0, 500.0

	req := CreateShowRequest{
		MovieID:   uuid.New(),
		ScreenID:  uuid.New(),
		StartTime: start,
		EndTime:   end,
		SeatPrices: &SeatClassPrices{
			Regular:  &reg,
			Premium:  &prem,
			Recliner: &rec,
		},
	}
	if err := req.Validate(); err != nil {
		t.Fatalf("expected valid class pricing request, got %v", err)
	}
	gotReg, gotPrem, gotRec := req.ResolvePrices()
	if gotReg != 200 || gotPrem != 350 || gotRec != 500 {
		t.Fatalf("unexpected resolved prices: %v, %v, %v", gotReg, gotPrem, gotRec)
	}

	base := 250.0
	legacy := CreateShowRequest{
		MovieID:   uuid.New(),
		ScreenID:  uuid.New(),
		StartTime: start,
		EndTime:   end,
		Price:     &base,
	}
	if err := legacy.Validate(); err != nil {
		t.Fatalf("expected valid legacy pricing request, got %v", err)
	}
	gotReg, gotPrem, gotRec = legacy.ResolvePrices()
	if gotReg != 250 || gotPrem != 250 || gotRec != 250 {
		t.Fatalf("unexpected legacy resolved prices: %v, %v, %v", gotReg, gotPrem, gotRec)
	}
}

func TestCreateCityRequest_Validate(t *testing.T) {
	req := CreateCityRequest{Name: "  Chennai  "}
	if err := req.Validate(); err != nil {
		t.Fatalf("expected valid city request, got %v", err)
	}
	if req.Name != "Chennai" {
		t.Fatalf("expected trimmed city name 'Chennai', got %q", req.Name)
	}

	empty := CreateCityRequest{Name: "   "}
	if err := empty.Validate(); err == nil {
		t.Fatalf("expected error for blank city name")
	}
}
