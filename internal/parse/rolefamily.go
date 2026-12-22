package parse

// roleFamily: the source's department first, then the title; the description is never read. In each stage two
// different outputs are a conflict, so unknown, and a conflict in the department stops there: the source's own
// evidence disagrees, so the title does not get to settle it. A department match is the source's evidence, origin api;
// a title match names its rule.
func (p *Parser) roleFamily(in Input, title haystack) Field {
	rules := p.ruleSet().kinds[kindFamily]
	if in.Department != "" {
		f, found := pick(matching(rules, newHaystack(in.Department)))
		if found {
			if f.Origin != "" {
				f.Origin = originAPI
			}
			return f
		}
	}
	f, _ := pick(matching(rules, title))
	return f
}
