package engine

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"

// nativeDiscoverySubject is an owned physical visibility value. The caller
// joins wake/script/contact effects separately before publishing either mask.
type nativeDiscoverySubject struct {
	bit              uint32
	class, detection uint32
	radius           float64
	vision           NativeUnitVision
}

func discoverySubject(bit uint32, rule rules.NativeUnitVisionRule, radius float64, vision NativeUnitVision) nativeDiscoverySubject {
	return nativeDiscoverySubject{bit: bit, class: rule.VisionClass, detection: rule.CanSee, radius: radius, vision: vision}
}

// applyNativeDiscoveryPair is UnitData::DoVision's two ordered mask writes for
// uncloaked subjects after the unit tree and global radius have been checked.
// The booleans mean ContactMade/the corresponding sighted trigger should run,
// not simply that direct sight changed. Only seenByPeer may wake the peer army.
func applyNativeDiscoveryPair(born, peer *nativeDiscoverySubject, distance int64) (seenByPeer, seesPeer bool) {
	within := func(radius float64) bool { return distance <= int64((radius+.5)*(radius+.5)) }
	if within(peer.radius) && peer.detection&born.class != 0 && born.vision.Direct&peer.bit == 0 {
		born.vision.Direct |= peer.bit
		born.vision.Ever |= born.vision.Direct
		born.vision.Temporary |= peer.bit
		seenByPeer = true
	}
	if within(born.radius) && born.detection&peer.class != 0 && peer.vision.Direct&born.bit == 0 {
		peer.vision.Direct |= born.bit
		peer.vision.Ever |= peer.vision.Direct
		seesPeer = peer.vision.Temporary&born.bit == 0
		peer.vision.Temporary |= born.bit
	}
	return seenByPeer, seesPeer
}
