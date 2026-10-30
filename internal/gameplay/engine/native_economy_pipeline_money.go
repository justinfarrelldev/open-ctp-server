package engine

// This certificate is ONLY Governor::TestSliderSettings' owned monetary scope;
// it never predicts foreign income or final ordinary empire treasury.
const NativeSourceSliderMoneyVersion = "ctp2-source-test-slider-own-money-v1"

type NativeSourceSliderMoney struct {
	Version     string                  `json:"version"`
	WholeEmpire bool                    `json:"whole_empire"`
	Treasury    int                     `json:"treasury"`
	Cities      []NativeSourceCityMoney `json:"cities"`
}
type NativeSourceCityMoney struct {
	ID                         string `json:"id"`
	GrossGold                  int    `json:"gross_gold"`
	NetGoldBeforeExplicitCosts int64  `json:"net_gold_before_explicit_costs"`
	Wages                      int    `json:"wages"`
	Upkeep                     int    `json:"upkeep"`
}
