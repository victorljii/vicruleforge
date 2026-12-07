package stages

const triageSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["verdict", "reason", "limitations", "rule_id", "severity", "message"],
  "properties": {
    "verdict": {"type": "string", "enum": ["expressible", "partial", "unexpressible"]},
    "reason": {"type": "string"},
    "limitations": {"type": "array", "items": {"type": "string"}},
    "rule_id": {"type": "string"},
    "severity": {"type": "string", "enum": ["error", "warning", "info", "hint"]},
    "message": {"type": "string"}
  }
}`
