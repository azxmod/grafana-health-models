package format

// Term is one allowed value of a field in the model file, with the short description the schema and the field
// reference show for it.
type Term struct{ Value, Description string }

// The format's own vocabulary: the parser accepts exactly these values, and the schema generator
// (cmd/schema) writes them, with the descriptions, into the JSON Schema and the field reference.
var (
	// Operators compare a signal's value with a fixed threshold.
	Operators = []Term{
		{"GreaterThan", "Greater than the threshold."},
		{"LessThan", "Less than the threshold."},
		{"LessThanOrEqual", "Less than or equal to the threshold."},
		{"GreaterThanOrEqual", "Greater than or equal to the threshold."},
		{"Equal", "Equal to the threshold."},
		{"NotEqual", "Not equal to the threshold."},
	}
	// AggregationUnits say what a roll-up's thresholds count.
	AggregationUnits = []Term{
		{"Absolute", "The thresholds are a number of children."},
		{"Percentage", "The thresholds are a percentage of the children, 0 to 100."},
	}
	// RefreshIntervals are the signal intervals the schema suggests; any ISO 8601 duration of at least 10 seconds
	// is accepted.
	RefreshIntervals = []Term{
		{"PT1M", "One minute."},
		{"PT5M", "Five minutes."},
		{"PT10M", "Ten minutes."},
		{"PT15M", "Fifteen minutes."},
		{"PT30M", "Thirty minutes."},
		{"PT1H", "One hour."},
		{"PT2H", "Two hours."},
	}
)

// Values lists the terms' values.
func Values(terms []Term) []string {
	out := make([]string, len(terms))
	for i, t := range terms {
		out[i] = t.Value
	}
	return out
}

// Descriptions maps the terms' values to their descriptions.
func Descriptions(terms []Term) map[string]string {
	out := make(map[string]string, len(terms))
	for _, t := range terms {
		out[t.Value] = t.Description
	}
	return out
}
