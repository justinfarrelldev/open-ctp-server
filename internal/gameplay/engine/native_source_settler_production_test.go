package engine

import (
	"errors"
	"testing"
)

func TestNativeSettlerProductionChargesWorkerAndFood(t *testing.T) {
	city := City{Population: 3, StoredFood: 190, Specialists: map[string]int{"POP_SCIENTIST": 1}}
	if err := payNativeSettlerPopulation(&city, 175); err != nil {
		t.Fatal(err)
	}
	if city.Population != 2 || city.StoredFood != 15 || city.Specialists["POP_SCIENTIST"] != 1 {
		t.Fatalf("unexpected production population/food: %+v", city)
	}
	city.StoredFood = 100
	if err := payNativeSettlerPopulation(&city, 175); err != nil || city.Population != 1 || city.StoredFood != 0 {
		t.Fatalf("food stock did not clamp at zero: population=%d food=%d err=%v", city.Population, city.StoredFood, err)
	}
	if err := payNativeSettlerPopulation(&city, 175); !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || city.Population != 1 {
		t.Fatal("settler production consumed the last citizen")
	}
	city.Population = 2
	city.Specialists["POP_SCIENTIST"] = 2
	if err := payNativeSettlerPopulation(&city, 175); !errors.Is(err, ErrNativeSourceTurnCallbacksUnavailable) || city.Population != 2 {
		t.Fatal("closed worker debit silently removed an assigned specialist")
	}
}
