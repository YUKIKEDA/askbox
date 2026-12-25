package investigation

const draftSchema = `{
  "type": "object",
  "properties": {
    "facts": {
      "type": "array",
      "items": {
        "type": "string",
        "minLength": 1,
        "maxLength": 300
      },
      "minItems": 0,
      "maxItems": 5
    },
    "hypotheses": {
      "type": "array",
      "items": {
        "type": "string",
        "minLength": 1,
        "maxLength": 300
      },
      "minItems": 0,
      "maxItems": 5
    },
    "unknown": {
      "type": "array",
      "items": {
        "type": "string",
        "minLength": 1,
        "maxLength": 300
      },
      "minItems": 0,
      "maxItems": 5
    },
    "next": {
      "type": "array",
      "items": {
        "type": "string",
        "minLength": 1,
        "maxLength": 300
      },
      "minItems": 0,
      "maxItems": 5
    },
    "flow": {
      "type": "array",
      "items": {
        "type": "object",
        "properties": {
          "title": {
            "type": "string",
            "minLength": 1,
            "maxLength": 300
          },
          "text": {
            "type": "string",
            "minLength": 1,
            "maxLength": 300
          },
          "choices": {
            "type": "array",
            "items": {
              "type": "object",
              "properties": {
                "label": {
                  "type": "string",
                  "minLength": 1,
                  "maxLength": 300
                },
                "next": {
                  "type": "integer",
                  "minimum": 0
                }
              },
              "required": [
                "label",
                "next"
              ],
              "additionalProperties": false
            },
            "minItems": 0,
            "maxItems": 5
          }
        },
        "required": [
          "title",
          "text",
          "choices"
        ],
        "additionalProperties": false
      },
      "minItems": 1,
      "maxItems": 10
    }
  },
  "required": [
    "facts",
    "hypotheses",
    "unknown",
    "next",
    "flow"
  ],
  "additionalProperties": false
}`
const termsSchema = `{"type": "object", "properties": {"terms": {"type": "array", "items": {"type": "string", "minLength": 1, "maxLength": 300}, "minItems": 0, "maxItems": 5}}, "required": ["terms"], "additionalProperties": false}`
