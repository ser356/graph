# internal/compile/gate.go

- evalGate · function · L25-L40 — func evalGate(expr string, data map[string]any) (bool, error)
- gateParser · struct · L42-L46 — gateParser
- skipWS · method · L48-L52 — func (p *gateParser) skipWS()
- parseExpr · method · L54-L89 — func (p *gateParser) parseExpr() (any, error)
- parseTerm · method · L91-L105 — func (p *gateParser) parseTerm() (any, error)
- parsePrimary · method · L107-L161 — func (p *gateParser) parsePrimary() (any, error)
- maybeCompare · method · L165-L185 — func (p *gateParser) maybeCompare(left any) (any, error)
- tryLiteral · method · L187-L209 — func (p *gateParser) tryLiteral() (any, bool, error)
- parseString · method · L211-L224 — func (p *gateParser) parseString() (any, bool, error)
- parseNumber · method · L226-L239 — func (p *gateParser) parseNumber() (any, error)
- parseList · method · L241-L266 — func (p *gateParser) parseList() (any, bool, error)
- parseIdent · method · L268-L283 — func (p *gateParser) parseIdent() (string, error)
- consume · method · L285-L292 — func (p *gateParser) consume(tok string) bool
- consumeIdent · method · L294-L309 — func (p *gateParser) consumeIdent(name string) bool
- lengthOf · function · L311-L323 — func lengthOf(v any) int
- compare · function · L325-L383 — func compare(op string, left, right any) (bool, error)
- toFloat · function · L385-L395 — func toFloat(v any) (float64, bool)
- inOp · function · L397-L409 — func inOp(left, right any) (bool, error)
