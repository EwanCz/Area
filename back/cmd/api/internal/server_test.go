package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestGetHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(&Server{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	// Decoded as a plain string, so the expected value comes from
	// openapi.yaml and not from the generated constant under test.
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Status != "pass" {
		t.Errorf("status = %q, want %q", body.Status, "pass")
	}
}

func TestGetAbout(t *testing.T) {
	doc := getAbout(t)

	if doc.Version == "" {
		t.Error("version is absent or empty, want the version of the build")
	}
	// A nil slice means the field is absent or served as null; openapi.yaml
	// requires it, and a client walks it without a null check.
	if doc.Services == nil {
		t.Error("services is absent or null, want an array, empty when the build registers no service")
	}
}

func TestGetAboutCatalogue(t *testing.T) {
	doc := getAbout(t)
	if len(doc.Services) == 0 {
		t.Skip("the build registers no service: the document has nothing to walk")
	}

	// The accepted values come from back/openapi.yaml, so a failure says the
	// document drifted from the contract, not that a constant was renamed.
	var (
		serviceID   = regexp.MustCompile(`^[a-z0-9_]+$`)
		authModes   = []string{"none", "oauth2"}
		nodeKinds   = []string{"action", "reaction", "condition"}
		detections  = []string{"webhook", "polling"}
		paramTypes  = []string{"string", "number", "boolean"}
		seenService = make(map[string]bool, len(doc.Services))
		seenType    = make(map[string]bool)
	)
	for _, service := range doc.Services {
		t.Run(service.ID, func(t *testing.T) {
			if !serviceID.MatchString(service.ID) {
				t.Errorf("id = %q, want lowercase letters, digits and _", service.ID)
			}
			if seenService[service.ID] {
				t.Errorf("id %q is served twice", service.ID)
			}
			seenService[service.ID] = true
			if service.Name == "" {
				t.Error("name is empty, want the name shown to the user")
			}
			if service.Description == "" {
				t.Error("description is empty, want what the service is")
			}
			if !slices.Contains(authModes, service.Auth) {
				t.Errorf("auth = %q, want one of %v", service.Auth, authModes)
			}
			if service.Nodes == nil {
				t.Fatal("nodes is absent or null, want an array")
			}

			for _, n := range service.Nodes {
				t.Run(n.Type, func(t *testing.T) {
					if prefix, name, found := strings.Cut(n.Type, "."); !found || prefix != service.ID || name == "" {
						t.Errorf("type = %q, want %q, a dot and the name of the node", n.Type, service.ID)
					}
					if seenType[n.Type] {
						t.Errorf("type %q is served twice", n.Type)
					}
					seenType[n.Type] = true
					if n.Name == "" {
						t.Error("name is empty, want the name shown in the builder")
					}
					if n.Description == "" {
						t.Error("description is empty, want what the node does")
					}
					if !slices.Contains(nodeKinds, n.Kind) {
						t.Errorf("kind = %q, want one of %v", n.Kind, nodeKinds)
					}
					if n.Params == nil {
						t.Error("params is absent or null, want an array, empty when the node takes nothing")
					}
					if n.Keys == nil {
						t.Error("keys is absent or null, want an array")
					}
					if n.Kind == "action" {
						if !slices.Contains(detections, n.Detection) {
							t.Errorf("detection = %q, want one of %v for an action", n.Detection, detections)
						}
					} else if n.Detection != "" {
						t.Errorf("detection = %q, want it absent for a %s", n.Detection, n.Kind)
					}
					if n.Kind == "condition" && !slices.Contains(n.Keys, "result") {
						t.Errorf("keys = %v, want the key result every condition publishes", n.Keys)
					}

					seenParam := make(map[string]bool, len(n.Params))
					for _, param := range n.Params {
						switch {
						case param.Name == "":
							t.Error("a parameter has an empty name")
						case seenParam[param.Name]:
							t.Errorf("parameter %q is served twice", param.Name)
						}
						seenParam[param.Name] = true
						if !slices.Contains(paramTypes, param.Type) {
							t.Errorf("parameter %q: type = %q, want one of %v", param.Name, param.Type, paramTypes)
						}
						if param.Description == "" {
							t.Errorf("parameter %q: description is empty, want what the user puts in it", param.Name)
						}
					}
				})
			}
		})
	}
}

// aboutDoc and the types under it mirror the About schema of
// back/openapi.yaml. The document is decoded into them, and not into the
// generated types, so the names and values the tests expect come from the
// contract and not from the code under test. A field left as a nil slice was
// absent or served as null, which the contract refuses.
type aboutDoc struct {
	Version  string         `json:"version"`
	Services []aboutService `json:"services"`
}

type aboutService struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Auth        string      `json:"auth"`
	Nodes       []aboutNode `json:"nodes"`
}

type aboutNode struct {
	Type        string       `json:"type"`
	Kind        string       `json:"kind"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Params      []aboutParam `json:"params"`
	Keys        []string     `json:"keys"`
	Detection   string       `json:"detection"`
}

type aboutParam struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Secret      bool   `json:"secret"`
	Description string `json:"description"`
}

// getAbout reads GET /api/about.json and returns the decoded document,
// failing the test when the response is not the 200 application/json
// back/openapi.yaml describes.
func getAbout(t *testing.T) aboutDoc {
	t.Helper()

	rec := httptest.NewRecorder()
	NewHandler(&Server{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/about.json", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var doc aboutDoc
	if err := json.NewDecoder(rec.Body).Decode(&doc); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return doc
}

func TestUndescribedRoute(t *testing.T) {
	tests := []struct {
		name, method, path string
		want               int
	}{
		{"unknown path", http.MethodGet, "/api/nope", http.StatusNotFound},
		{"route without the /api prefix", http.MethodGet, "/health", http.StatusNotFound},
		{"wrong method", http.MethodPost, "/api/health", http.StatusMethodNotAllowed},
		{"wrong method on about.json", http.MethodPost, "/api/about.json", http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			NewHandler(&Server{}).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
