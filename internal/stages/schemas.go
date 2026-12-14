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

const synthesizeSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["rule_body_yaml", "rationale", "extra_cases"],
  "properties": {
    "rule_body_yaml": {"type": "string"},
    "rationale": {"type": "string"},
    "extra_cases": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["expect", "code"],
        "properties": {
          "expect": {"type": "string", "enum": ["invalid", "valid"]},
          "code": {"type": "string"}
        }
      }
    }
  }
}`

const suggestSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["cases"],
  "properties": {
    "cases": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["title", "code"],
        "properties": {
          "title": {"type": "string"},
          "code": {"type": "string"}
        }
      }
    }
  }
}`

const repairSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["rule_body_yaml", "rationale"],
  "properties": {
    "rule_body_yaml": {"type": "string"},
    "rationale": {"type": "string"}
  }
}`
