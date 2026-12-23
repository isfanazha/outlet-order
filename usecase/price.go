package usecase

import (
	"time"

	"outlet-order/models"
	"outlet-order/util"
)

type tariff struct {
	flagFall int64
	perKm    int64
	min      int64
}

var tariffs = map[string]tariff{
	"REGULAR":  {flagFall: 9000, perKm: 6500, min: 50000},
	"PREMIUM":  {flagFall: 18000, perKm: 12500, min: 100000},
	"ELECTRIC": {flagFall: 10000, perKm: 7000, min: 60000},
}

const edcFee = 2500

func calcFare(fleet string, km int64, at time.Time) (int64, bool) {
	t, ok := tariffs[fleet]
	if !ok {
		return 0, false
	}
	fare := t.flagFall + t.perKm*km
	if h := at.In(util.WIB).Hour(); h >= 23 || h < 4 {
		fare = fare * 120 / 100
	}
	if fare < t.min {
		fare = t.min
	}
	return util.RoundUp(fare, 1000), true
}

func adminFee(method string) int64 {
	if method == models.MethodEDC {
		return edcFee
	}
	return 0
}
