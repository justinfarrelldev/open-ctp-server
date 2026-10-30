package visibility

import (
	"context"
	"fmt"
	"math"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/engine"
)

const SettlementSiteQuoteVersion = "ctp2-observed-settlement-site-v1"

type SettlementSiteQuote struct {
	Version   string `json:"version"`
	PlayerID  string `json:"player_id"`
	Revision  int64  `json:"revision"`
	Turn      int    `json:"turn"`
	TileID    string `json:"tile_id"`
	Known     bool   `json:"known"`
	Available bool   `json:"available"`
}

// QuoteSettlementSites shares ordinary CitySiteAvailable over ONLY authorized
// current cells. Positive knowledge needs all adjacent city-presence facts;
// an observed exclusion independently proves false. No unit permission is granted.
func QuoteSettlementSites(ctx context.Context, p Projection, requested []string) ([]SettlementSiteQuote, error) {
	if ctx == nil || p.World == nil || p.ViewerPlayerID == "" || p.Revision < 0 || p.Turn < 0 || len(requested) > 4096 || len(p.Tiles) > 1<<20 || len(p.Cities) > 1<<20 {
		return nil, fmt.Errorf("invalid settlement site request")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w := p.World
	if w.Width < 1 || w.Height < 1 || w.Width > 1<<30 || w.Height > 1<<30 || w.MinX > math.MaxInt-w.Width+1 || w.MinY > math.MaxInt-w.Height+1 || w.WrapY && !w.WrapX || (w.WrapX || w.WrapY) && (w.MinX != 0 || w.MinY != 0) {
		return nil, fmt.Errorf("unsupported settlement site geometry")
	}
	tiles := make(map[string]TileProjection, len(p.Tiles))
	points := make(map[[2]int]TileProjection, len(p.Tiles))
	centers := make(map[[2]int]engine.Tile)
	for _, t := range p.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if t.ID == "" || tiles[t.ID].ID != "" || t.X < w.MinX || t.Y < w.MinY || uint(t.X)-uint(w.MinX) >= uint(w.Width) || uint(t.Y)-uint(w.MinY) >= uint(w.Height) {
			return nil, fmt.Errorf("invalid/duplicate settlement site cell")
		}
		tiles[t.ID] = t
		if !t.Stale && t.Observed == p.Turn {
			key := [2]int{t.X - w.MinX, t.Y - w.MinY}
			if points[key].ID != "" {
				return nil, fmt.Errorf("duplicate settlement site geometry")
			}
			points[key] = t
		}
	}
	for _, c := range p.Cities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if t, ok := tiles[c.TileID]; ok && !t.Stale && !c.Stale && t.Observed == p.Turn && c.Observed == p.Turn {
			key := [2]int{t.X - w.MinX, t.Y - w.MinY}
			if _, ok := centers[key]; ok {
				return nil, fmt.Errorf("duplicate current city position")
			}
			centers[key] = engine.Tile{ID: t.ID, X: t.X, Y: t.Y}
		}
	}
	out := make([]SettlementSiteQuote, 0, len(requested))
	seen := make(map[string]bool)
	for _, id := range requested {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if id == "" || seen[id] {
			return nil, fmt.Errorf("duplicate/empty requested settlement site")
		}
		seen[id] = true
		q := SettlementSiteQuote{Version: SettlementSiteQuoteVersion, PlayerID: p.ViewerPlayerID, Revision: p.Revision, Turn: p.Turn, TileID: id}
		t, ok := tiles[id]
		if !ok || t.Stale || t.Observed != p.Turn {
			out = append(out, q)
			continue
		}
		site := engine.Tile{ID: t.ID, X: t.X, Y: t.Y}
		if t.InfluenceCityID != nil {
			site.InfluenceCityID = *t.InfluenceCityID
		}
		q.Known = t.InfluenceCityID != nil
		nearby := make([]engine.Tile, 0, 9)
		// One prepared sparse index, at most9 lookups per requested site. Distant
		// authorized centers cannot affect this ordinary adjacency predicate.
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				nx, ny := t.X-w.MinX+dx, t.Y-w.MinY+dy
				if w.WrapX {
					nx = (nx + w.Width) % w.Width
				}
				if w.WrapY {
					ny = (ny + w.Height) % w.Height
				}
				if nx < 0 || ny < 0 || nx >= w.Width || ny >= w.Height {
					continue
				}
				key := [2]int{nx, ny}
				if points[key].ID == "" {
					q.Known = false
				}
				if center, ok := centers[key]; ok {
					nearby = append(nearby, center)
				}
			}
		}
		if !engine.CitySiteAvailable(site, nearby, w.Geometry()) {
			q.Known = true
			q.Available = false
		} else {
			q.Available = q.Known
		}
		out = append(out, q)
	}
	return out, nil
}
