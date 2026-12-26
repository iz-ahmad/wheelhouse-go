package wheelhousetest

// SetLimit lowers how many records Keys reads before giving up.
func SetLimit(p *Panel, records int) { p.limit = records }
