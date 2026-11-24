package diplomacy

// DiplomaticDecision separates unavailable intelligence from known false. A
// known decision may still depend on explicitly labelled observed estimates.
type DiplomaticDecision struct{ Value, Known, Estimated bool }

func DiplomaticKnown(value bool) DiplomaticDecision {
	return DiplomaticDecision{Value: value, Known: true}
}
func DiplomaticNot(value DiplomaticDecision) DiplomaticDecision {
	if value.Known {
		value.Value = !value.Value
	}
	return value
}
func DiplomaticAnd(values ...DiplomaticDecision) DiplomaticDecision {
	result := DiplomaticKnown(true)
	for _, value := range values {
		if value.Known && !value.Value {
			return value
		}
		result.Known = result.Known && value.Known
		result.Estimated = result.Estimated || value.Estimated
	}
	if !result.Known {
		return DiplomaticDecision{}
	}
	return result
}
func DiplomaticOr(values ...DiplomaticDecision) DiplomaticDecision {
	result := DiplomaticKnown(false)
	for _, value := range values {
		if value.Known && value.Value {
			return value
		}
		result.Known = result.Known && value.Known
		result.Estimated = result.Estimated || value.Estimated
	}
	if !result.Known {
		return DiplomaticDecision{}
	}
	return result
}

// Unknown conditions can still choose a known outcome when BOTH branches
// independently agree. Preserve either branch's possible estimate dependency.
func DiplomaticChoice(condition *bool, positive, negative DiplomaticDecision) DiplomaticDecision {
	if condition != nil {
		if *condition {
			return positive
		}
		return negative
	}
	if positive.Known && negative.Known && positive.Value == negative.Value {
		return DiplomaticDecision{Value: positive.Value, Known: true, Estimated: positive.Estimated || negative.Estimated}
	}
	return DiplomaticDecision{}
}
func DiplomaticNumber(value *int64, predicate func(int64) bool, estimated bool) DiplomaticDecision {
	if value == nil {
		return DiplomaticDecision{}
	}
	return DiplomaticDecision{Value: predicate(*value), Known: true, Estimated: estimated}
}
func DiplomaticRelative(value DiplomaticStrengthKnowledge, predicate func(DiplomaticStrength) bool) DiplomaticDecision {
	if !value.Known {
		return DiplomaticDecision{}
	}
	return DiplomaticDecision{Value: predicate(value.Category), Known: true, Estimated: value.Estimated}
}
