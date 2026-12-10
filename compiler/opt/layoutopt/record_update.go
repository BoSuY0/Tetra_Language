package layoutopt

type FieldUpdate struct {
	Reads []int
	Write int
}

// ScalarRecordDiscardSlot selects an unobserved slot for any initializer that
// must run even when its result is unused. It adds no slots to the frame.
func ScalarRecordDiscardSlot(repr string, observed []bool) (int, bool) {
	if !PolicyForRepresentation(repr).MayScalarReplace {
		return 0, false
	}
	for slot, used := range observed {
		if !used {
			return slot, true
		}
	}
	return 0, false
}

// RecordUpdate keeps only the initial scalar values used before a write and
// stores only the fields actually changed by the update.
func RecordUpdate(fields int, updates []FieldUpdate) (load, store []int, ok bool) {
	if fields <= 0 || len(updates) == 0 {
		return nil, nil, false
	}
	read, written := make([]bool, fields), make([]bool, fields)
	for _, update := range updates {
		if update.Write < 0 || update.Write >= fields {
			return nil, nil, false
		}
		for _, slot := range update.Reads {
			if slot < 0 || slot >= fields {
				return nil, nil, false
			}
			if !written[slot] {
				read[slot] = true
			}
		}
		written[update.Write] = true
	}
	for slot := range fields {
		if read[slot] {
			load = append(load, slot)
		}
		if written[slot] {
			store = append(store, slot)
		}
	}
	return load, store, len(load)+len(store) < 2*fields
}
