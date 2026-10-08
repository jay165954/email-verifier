package api

import (
	_ "embed"
	"net/http"
)

// OpenAPISpecJSON contains the OpenAPI 3.1.0 specification in JSON format
const OpenAPISpecJSON = `{
  "openapi": "3.1.0",
  "info": {
    "title": "Email Verifier Pro Developer API",
    "version": "1.0.0",
    "description": "High-performance enterprise email verification API with real-time SMTP handshakes, MX validation, disposable domain detection, syntax checks, and bulk processing.",
    "contact": {
      "name": "Email Verifier Pro Support",
      "url": "https://emailverifierpro.com/support"
    }
  },
  "servers": [
    {
      "url": "http://localhost:8080",
      "description": "Local Development Server"
    },
    {
      "url": "https://api.emailverifierpro.com",
      "description": "Production Server"
    }
  ],
  "security": [
    {
      "BearerAuth": []
    },
    {
      "ApiKeyAuth": []
    }
  ],
  "paths": {
    "/api/v1/verify": {
      "post": {
        "summary": "Verify single email address",
        "description": "Performs syntax checking, MX record resolution, disposable domain detection, and direct port-25 SMTP handshake.",
        "operationId": "verifyEmail",
        "security": [
          { "BearerAuth": [] },
          { "ApiKeyAuth": [] }
        ],
        "parameters": [
          {
            "name": "Idempotency-Key",
            "in": "header",
            "required": false,
            "description": "Unique key to ensure idempotent execution without double deduction",
            "schema": { "type": "string", "maxLength": 128 }
          }
        ],
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "$ref": "#/components/schemas/VerifyRequest"
              }
            }
          }
        },
        "responses": {
          "200": {
            "description": "Verification succeeded",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/SingleVerificationResponseEnvelope"
                }
              }
            }
          },
          "400": {
            "description": "Validation error",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/ValidationErrorResponse"
                }
              }
            }
          },
          "401": {
            "description": "Unauthorized / Invalid API Key",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/ErrorResponse"
                }
              }
            }
          },
          "402": {
            "description": "Insufficient credits",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/ErrorResponse"
                }
              }
            }
          },
          "429": {
            "description": "Rate limit exceeded",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/ErrorResponse"
                }
              }
            }
          }
        }
      }
    },
    "/api/v1/bulk": {
      "post": {
        "summary": "Submit batch verification job",
        "description": "Accepts an array of email addresses or a multipart CSV file. Processes asynchronously with Redis job queue.",
        "operationId": "submitBulkJob",
        "security": [
          { "BearerAuth": [] },
          { "ApiKeyAuth": [] }
        ],
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "$ref": "#/components/schemas/BulkJSONRequest"
              }
            },
            "multipart/form-data": {
              "schema": {
                "type": "object",
                "properties": {
                  "file": {
                    "type": "string",
                    "format": "binary",
                    "description": "CSV file containing an 'email' column header"
                  }
                },
                "required": ["file"]
              }
            }
          }
        },
        "responses": {
          "202": {
            "description": "Batch job accepted for processing",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/BulkUploadResponseEnvelope"
                }
              }
            }
          },
          "400": {
            "description": "Validation error or invalid CSV structure",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/ValidationErrorResponse"
                }
              }
            }
          },
          "402": {
            "description": "Insufficient credits for batch size",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/ErrorResponse"
                }
              }
            }
          }
        }
      }
    },
    "/api/v1/results": {
      "get": {
        "summary": "List verification results (paginated)",
        "description": "Retrieves historical single verification results for the authenticated user.",
        "operationId": "listResults",
        "parameters": [
          {
            "name": "page",
            "in": "query",
            "required": false,
            "description": "Page number (1-based)",
            "schema": { "type": "integer", "default": 1 }
          },
          {
            "name": "limit",
            "in": "query",
            "required": false,
            "description": "Number of items per page (1 to 100)",
            "schema": { "type": "integer", "default": 20 }
          },
          {
            "name": "status",
            "in": "query",
            "required": false,
            "description": "Filter by status: deliverable, undeliverable, risky, unknown",
            "schema": { "type": "string" }
          },
          {
            "name": "search",
            "in": "query",
            "required": false,
            "description": "Search keyword for email or domain",
            "schema": { "type": "string" }
          }
        ],
        "responses": {
          "200": {
            "description": "Paginated verification results",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/PaginatedResultsResponse"
                }
              }
            }
          }
        }
      }
    },
    "/api/v1/results/{id}": {
      "get": {
        "summary": "Get verification result by ID",
        "description": "Fetches a single verification result by its unique identifier.",
        "operationId": "getResultById",
        "parameters": [
          {
            "name": "id",
            "in": "path",
            "required": true,
            "description": "Verification result ID",
            "schema": { "type": "string" }
          }
        ],
        "responses": {
          "200": {
            "description": "Verification result found",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/SingleResultResponseEnvelope"
                }
              }
            }
          },
          "404": {
            "description": "Verification result not found",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/ErrorResponse"
                }
              }
            }
          }
        }
      }
    },
    "/api/v1/jobs": {
      "get": {
        "summary": "List bulk verification jobs (paginated)",
        "description": "Retrieves the user's bulk verification jobs.",
        "operationId": "listJobs",
        "parameters": [
          {
            "name": "page",
            "in": "query",
            "required": false,
            "description": "Page number (1-based)",
            "schema": { "type": "integer", "default": 1 }
          },
          {
            "name": "limit",
            "in": "query",
            "required": false,
            "description": "Items per page (max 100)",
            "schema": { "type": "integer", "default": 20 }
          }
        ],
        "responses": {
          "200": {
            "description": "Paginated list of jobs",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/PaginatedJobsResponse"
                }
              }
            }
          }
        }
      }
    },
    "/api/v1/jobs/{id}": {
      "get": {
        "summary": "Get bulk verification job by ID",
        "description": "Returns progress percentage, counts (deliverable, undeliverable, risky), and execution status.",
        "operationId": "getJobById",
        "parameters": [
          {
            "name": "id",
            "in": "path",
            "required": true,
            "description": "Bulk verification job ID",
            "schema": { "type": "string" }
          }
        ],
        "responses": {
          "200": {
            "description": "Job details found",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/SingleJobResponseEnvelope"
                }
              }
            }
          },
          "404": {
            "description": "Bulk job not found",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/ErrorResponse"
                }
              }
            }
          }
        }
      }
    },
    "/api/v1/credits": {
      "get": {
        "summary": "Get credit balance and usage metrics",
        "description": "Returns current available credits, reserved credits, and lifetime consumption metrics.",
        "operationId": "getCredits",
        "responses": {
          "200": {
            "description": "Credit balance retrieved",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/CreditsResponseEnvelope"
                }
              }
            }
          }
        }
      }
    },
    "/api/v1/webhooks": {
      "get": {
        "summary": "List webhook endpoints",
        "description": "Lists customer-configured webhook notification endpoints (secrets strictly hidden).",
        "operationId": "listWebhooks",
        "responses": {
          "200": { "description": "List of configured webhooks" }
        }
      },
      "post": {
        "summary": "Create webhook endpoint",
        "description": "Registers a new webhook listener URL and returns the signing secret ONCE.",
        "operationId": "createWebhook",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": {
                "type": "object",
                "required": ["url"],
                "properties": {
                  "url": { "type": "string", "example": "https://api.mycrm.com/webhooks/verifier" },
                  "events": { "type": "array", "items": { "type": "string" }, "example": ["verification.completed", "bulk.completed"] }
                }
              }
            }
          }
        },
        "responses": {
          "201": { "description": "Webhook endpoint created with signing secret" }
        }
      }
    },
    "/api/v1/webhooks/{id}": {
      "get": {
        "summary": "Get webhook endpoint",
        "description": "Returns webhook metadata without the signing secret.",
        "operationId": "getWebhookById",
        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }],
        "responses": { "200": { "description": "Webhook details" } }
      },
      "put": {
        "summary": "Update webhook endpoint",
        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }],
        "responses": { "200": { "description": "Updated webhook" } }
      },
      "delete": {
        "summary": "Delete webhook endpoint",
        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }],
        "responses": { "200": { "description": "Deleted webhook" } }
      }
    },
    "/api/v1/webhooks/{id}/rotate": {
      "post": {
        "summary": "Rotate webhook signing secret",
        "description": "Revokes current signing secret and returns a new secret ONCE.",
        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }],
        "responses": { "200": { "description": "Secret rotated" } }
      }
    },
    "/api/v1/webhooks/{id}/ping": {
      "post": {
        "summary": "Send test webhook ping",
        "description": "Dispatches a signed test event to verify endpoint connectivity.",
        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }],
        "responses": { "200": { "description": "Ping dispatched" } }
      }
    },
    "/api/v1/webhooks/{id}/deliveries": {
      "get": {
        "summary": "List delivery history for webhook",
        "parameters": [
          { "name": "id", "in": "path", "required": true, "schema": { "type": "string" } },
          { "name": "limit", "in": "query", "schema": { "type": "integer", "default": 20 } },
          { "name": "offset", "in": "query", "schema": { "type": "integer", "default": 0 } }
        ],
        "responses": { "200": { "description": "Delivery history" } }
      }
    },
    "/api/v1/webhooks/deliveries/{id}/retry": {
      "post": {
        "summary": "Manually retry webhook delivery",
        "description": "Immediately re-dispatches a failed delivery without waiting for exponential backoff.",
        "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }],
        "responses": { "200": { "description": "Delivery re-attempted" } }
      }
    }
  },
  "components": {
    "securitySchemes": {
      "BearerAuth": {
        "type": "http",
        "scheme": "bearer",
        "bearerFormat": "API Key or JWT",
        "description": "Authenticate using your API key: 'Authorization: Bearer vfy_live_...'"
      },
      "ApiKeyAuth": {
        "type": "apiKey",
        "in": "header",
        "name": "X-API-Key",
        "description": "Authenticate using your API key in header: 'X-API-Key: vfy_live_...'"
      }
    },
    "schemas": {
      "VerifyRequest": {
        "type": "object",
        "required": ["email"],
        "properties": {
          "email": {
            "type": "string",
            "format": "email",
            "maxLength": 254,
            "example": "alex@company.com"
          },
          "force_reverify": {
            "type": "boolean",
            "default": false,
            "description": "Force fresh verification bypassing the 7-day cache"
          }
        }
      },
      "BulkJSONRequest": {
        "type": "object",
        "properties": {
          "emails": {
            "type": "array",
            "items": { "type": "string" },
            "example": ["alice@domain.com", "bob@agency.io"]
          },
          "file_name": {
            "type": "string",
            "example": "march_leads.csv"
          },
          "csv_data": {
            "type": "string",
            "description": "Raw CSV string data"
          }
        }
      },
      "DeveloperResultDTO": {
        "type": "object",
        "properties": {
          "id": { "type": "string" },
          "email": { "type": "string" },
          "status": { "type": "string", "enum": ["deliverable", "undeliverable", "risky", "unknown"] },
          "score": { "type": "integer", "minimum": 0, "maximum": 100 },
          "risk_level": { "type": "string", "enum": ["low", "medium", "high", "unknown"] },
          "reason": { "type": "string" },
          "is_deliverable": { "type": "boolean" },
          "is_risky": { "type": "boolean" },
          "is_disposable": { "type": "boolean" },
          "is_role": { "type": "boolean" },
          "is_catch_all": { "type": "boolean" },
          "domain": { "type": "string" },
          "provider": { "type": "string" },
          "verified_at": { "type": "string", "format": "date-time" },
          "verification_duration": { "type": "number" },
          "freshness": { "type": "string" },
          "is_cached": { "type": "boolean" }
        }
      },
      "DeveloperJobDTO": {
        "type": "object",
        "properties": {
          "id": { "type": "string" },
          "file_name": { "type": "string" },
          "status": { "type": "string", "enum": ["pending", "processing", "completed", "failed", "cancelled"] },
          "total_rows": { "type": "integer" },
          "unique_emails": { "type": "integer" },
          "processed_count": { "type": "integer" },
          "deliverable_count": { "type": "integer" },
          "undeliverable_count": { "type": "integer" },
          "risky_count": { "type": "integer" },
          "unknown_count": { "type": "integer" },
          "progress_percent": { "type": "number" },
          "credits_reserved": { "type": "integer" },
          "credits_consumed": { "type": "integer" },
          "credits_refunded": { "type": "integer" },
          "created_at": { "type": "string", "format": "date-time" },
          "completed_at": { "type": "string", "format": "date-time", "nullable": true }
        }
      },
      "DeveloperCreditsDTO": {
        "type": "object",
        "properties": {
          "balance": { "type": "integer" },
          "reserved": { "type": "integer" },
          "available": { "type": "integer" },
          "lifetime_purchased": { "type": "integer" },
          "lifetime_consumed": { "type": "integer" },
          "updated_at": { "type": "string", "format": "date-time" }
        }
      },
      "SingleVerificationResponseEnvelope": {
        "type": "object",
        "properties": {
          "success": { "type": "boolean", "example": true },
          "data": { "$ref": "#/components/schemas/DeveloperResultDTO" },
          "request_id": { "type": "string", "example": "req_84f93a12" }
        }
      },
      "SingleResultResponseEnvelope": {
        "type": "object",
        "properties": {
          "success": { "type": "boolean", "example": true },
          "data": { "$ref": "#/components/schemas/DeveloperResultDTO" },
          "request_id": { "type": "string" }
        }
      },
      "SingleJobResponseEnvelope": {
        "type": "object",
        "properties": {
          "success": { "type": "boolean", "example": true },
          "data": { "$ref": "#/components/schemas/DeveloperJobDTO" },
          "request_id": { "type": "string" }
        }
      },
      "CreditsResponseEnvelope": {
        "type": "object",
        "properties": {
          "success": { "type": "boolean", "example": true },
          "data": { "$ref": "#/components/schemas/DeveloperCreditsDTO" },
          "request_id": { "type": "string" }
        }
      },
      "BulkUploadResponseEnvelope": {
        "type": "object",
        "properties": {
          "success": { "type": "boolean", "example": true },
          "data": {
            "type": "object",
            "properties": {
              "job_id": { "type": "string" },
              "file_name": { "type": "string" },
              "status": { "type": "string" },
              "total_rows": { "type": "integer" },
              "unique_emails": { "type": "integer" },
              "duplicates_removed": { "type": "integer" },
              "credits_reserved": { "type": "integer" },
              "created_at": { "type": "string", "format": "date-time" }
            }
          },
          "request_id": { "type": "string" }
        }
      },
      "PaginatedResultsResponse": {
        "type": "object",
        "properties": {
          "success": { "type": "boolean", "example": true },
          "data": {
            "type": "array",
            "items": { "$ref": "#/components/schemas/DeveloperResultDTO" }
          },
          "pagination": { "$ref": "#/components/schemas/PaginationMeta" },
          "request_id": { "type": "string" }
        }
      },
      "PaginatedJobsResponse": {
        "type": "object",
        "properties": {
          "success": { "type": "boolean", "example": true },
          "data": {
            "type": "array",
            "items": { "$ref": "#/components/schemas/DeveloperJobDTO" }
          },
          "pagination": { "$ref": "#/components/schemas/PaginationMeta" },
          "request_id": { "type": "string" }
        }
      },
      "PaginationMeta": {
        "type": "object",
        "properties": {
          "page": { "type": "integer", "example": 1 },
          "limit": { "type": "integer", "example": 20 },
          "total": { "type": "integer", "example": 120 },
          "total_pages": { "type": "integer", "example": 6 },
          "has_more": { "type": "boolean", "example": true }
        }
      },
      "ValidationErrorItem": {
        "type": "object",
        "properties": {
          "field": { "type": "string", "example": "email" },
          "message": { "type": "string", "example": "Field 'email' is required" },
          "code": { "type": "string", "example": "REQUIRED_FIELD" }
        }
      },
      "ValidationErrorResponse": {
        "type": "object",
        "properties": {
          "success": { "type": "boolean", "example": false },
          "error": { "type": "string", "example": "Bad Request" },
          "code": { "type": "string", "example": "VALIDATION_ERROR" },
          "message": { "type": "string", "example": "Validation failed for request parameters" },
          "status": { "type": "integer", "example": 400 },
          "errors": {
            "type": "array",
            "items": { "$ref": "#/components/schemas/ValidationErrorItem" }
          },
          "request_id": { "type": "string" }
        }
      },
      "ErrorResponse": {
        "type": "object",
        "properties": {
          "success": { "type": "boolean", "example": false },
          "error": { "type": "string", "example": "Unauthorized" },
          "code": { "type": "string", "example": "UNAUTHORIZED" },
          "message": { "type": "string", "example": "Invalid API key" },
          "status": { "type": "integer", "example": 401 },
          "request_id": { "type": "string" }
        }
      }
    }
  }
}`

// OpenAPISpecHandler serves the raw OpenAPI JSON specification
func OpenAPISpecHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(OpenAPISpecJSON))
	}
}

// OpenAPIDocsHandler serves an interactive modern API documentation explorer
func OpenAPIDocsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		html := `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Email Verifier Pro API Documentation</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5.11.0/swagger-ui.css" />
  <style>
    body {
      margin: 0;
      background-color: #0b0f19;
      color: #f1f5f9;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
    }
    .swagger-ui {
      filter: invert(88%) hue-rotate(180deg);
    }
    .swagger-ui .topbar { display: none; }
    .header-bar {
      background: #111827;
      padding: 1.25rem 2rem;
      border-bottom: 1px solid #1f2937;
      display: flex;
      align-items: center;
      justify-content: space-between;
    }
    .header-title {
      font-size: 1.25rem;
      font-weight: 700;
      color: #60a5fa;
      letter-spacing: -0.025em;
    }
    .header-badge {
      background: #1e3a8a;
      color: #93c5fd;
      padding: 0.25rem 0.75rem;
      border-radius: 9999px;
      font-size: 0.8rem;
      font-weight: 600;
    }
  </style>
</head>
<body>
  <div class="header-bar">
    <div class="header-title">Email Verifier Pro &mdash; Developer API v1</div>
    <div class="header-badge">OpenAPI 3.1.0</div>
  </div>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5.11.0/swagger-ui-bundle.js" crossorigin></script>
  <script>
    window.onload = () => {
      window.ui = SwaggerUIBundle({
        url: '/openapi.json',
        dom_id: '#swagger-ui',
        deepLinking: true,
        presets: [
          SwaggerUIBundle.presets.apis,
          SwaggerUIBundle.SwaggerUIStandalonePreset
        ],
        layout: "BaseLayout"
      });
    };
  </script>
</body>
</html>`
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(html))
	}
}
