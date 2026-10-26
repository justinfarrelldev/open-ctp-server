package visibility

func (p Projection) tileDelta(from, to TileProjection) (int, int) {
	if geometry := p.World.Geometry(); geometry != nil {
		return geometry.Delta(from.X, from.Y, to.X, to.Y)
	}
	return to.X - from.X, to.Y - from.Y
}
func (p Projection) tileDistance(from, to TileProjection) int {
	dx, dy := p.tileDelta(from, to)
	return abs(dx) + abs(dy)
}
func (p Projection) adjacent(from, to TileProjection) bool {
	dx, dy := p.tileDelta(from, to)
	return (dx != 0 || dy != 0) && abs(dx) <= 1 && abs(dy) <= 1
}
