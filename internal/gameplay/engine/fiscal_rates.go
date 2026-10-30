package engine

const OwnFiscalRatesVersion = "ctp2-observed-own-fiscal-rates-v1"

type OwnFiscalRatesProjection struct {
	Version            string `json:"version"`
	PlayerID           string `json:"player_id"`
	Revision           int64  `json:"revision"`
	Turn               int    `json:"turn"`
	SciencePercent     *int   `json:"science_percent,omitempty"`
	PublicWorksPercent *int   `json:"public_works_percent,omitempty"`
	MaxSciencePercent  *int   `json:"max_science_percent,omitempty"`
}

// OwnFiscalRates shares the actual ordinary science clamp. Raw native cap must
// be exactly integer-percent AND agree with actual current ordinary effects;
// rounded metadata/missing current fields are never source default evidence.
func (i *Inspector) OwnFiscalRates(playerID string) *OwnFiscalRatesProjection {
	if i == nil || i.runtime == nil {
		return nil
	}
	player, known := playerByIDValue(i.state, playerID)
	if !known {
		return nil
	}
	nation := nationForID(&i.state, player.NationID)
	if nation == nil {
		return nil
	}
	government, known := i.runtime.Government(nation.GovernmentID)
	if !known || government.Fiscal == nil {
		return nil
	}
	out := &OwnFiscalRatesProjection{Version: OwnFiscalRatesVersion, PlayerID: playerID, Revision: i.state.Revision, Turn: i.state.Phase.Turn}
	if nation.SciencePercent != nil {
		value := *nation.SciencePercent
		out.SciencePercent = &value
	}
	if nation.PublicWorksPercent != nil {
		value := *nation.PublicWorksPercent
		out.PublicWorksPercent = &value
	}
	if native, exact := government.Fiscal.ExactSciencePercent(); exact {
		hundred := 100
		actual := nationSciencePercent(Nation{SciencePercent: &hundred}, maxSciencePercentForNation(*nation))
		if native == actual {
			out.MaxSciencePercent = &actual
		}
	}
	return out
}
