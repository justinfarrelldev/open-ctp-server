package engine

import "testing"

func TestManagementTimingNonactiveOpenPlannerUsesOrdinaryResolverAuthority(t *testing.T) {
	for _, mode := range []string{"simultaneous", "hybrid"} {
		for _, controller := range []string{ControllerHuman, ControllerAI} {
			t.Run(mode+"/"+controller, func(t *testing.T) {
				for _, kind := range []string{CommandSetPublicWorksRate, CommandQueueProduction} {
					s := managementCityState(t, mode, controller)
					s.Players[1].Controller = controller
					s.Cities[0].OwnerID = "player-b"
					s.Tiles[0].OwnerID = "player-b"
					body := []byte(`{"public_works_percent":58}`)
					want := EventPublicWorksRateChanged
					if kind == CommandQueueProduction {
						body = []byte(`{"city_id":"city","item":{"id":"U"}}`)
						want = "production.queued"
					}
					next, events, _, err := Apply(s, Command{SchemaVersion: CommandSchemaV1, ID: "other-open-planner", ActorPlayerID: "player-b", Type: kind, Payload: body}, s.Rules, fixtureSources())
					if err != nil {
						t.Fatal(kind, err)
					}
					if events[0].Type != want || next.Phase.ActivePlayerIndex != 0 || next.Phase.ResolutionLocked {
						t.Fatal("ordinary eligible non-active planner did not execute current management")
					}
					if kind == CommandQueueProduction && len(next.Cities[0].Queue) != 1 {
						t.Fatal("non-active planner production did not execute")
					}
				}
			})
		}
	}
}
