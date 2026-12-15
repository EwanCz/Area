package about

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/internal/connectors"
	"github.com/EwanCz/Area/back/internal/node"
)

// The members of every object of the About schema of back/openapi.yaml. The
// expected key sets come from the contract, so a failure says the document
// drifted from what the generated clients read, not that a field was renamed.
var (
	serviceKeys = []string{"auth", "description", "id", "name", "nodes"}
	nodeKeys    = []string{"description", "keys", "kind", "name", "params", "type"}
	paramKeys   = []string{"description", "name", "required", "secret", "type"}
	// pickers are the values of `picker` the contract lists.
	pickers = []string{"github.repositories"}
)

// The builder offers the repositories of the user for the parameter repository
// of the GitHub nodes, and offers nothing for any other parameter: the client
// reads this member and knows no service. The expected parameters are written
// here, from the issue, and not read from the registry under test.
func TestOnlyTheRepositoryOfTheGitHubNodesHasAPicker(t *testing.T) {
	services, err := GenerateServices()
	if err != nil {
		t.Fatalf("GenerateServices(): %v", err)
	}
	want := map[string]bool{
		"github.pull_request_opened/repository":  true,
		"github.comment_pull_request/repository": true,
		"github.issue_opened/repository":         true,
		"github.create_issue/repository":         true,
	}
	got := map[string]bool{}
	for _, service := range services {
		for _, n := range service.Nodes {
			for _, p := range n.Params {
				if p.Picker == nil {
					continue
				}
				got[n.Type+"/"+p.Name] = true
				if string(*p.Picker) != "github.repositories" {
					t.Errorf("%s/%s: picker = %q, want github.repositories", n.Type, p.Name, *p.Picker)
				}
			}
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("parameters with a picker = %v, want %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
}

// A client reads the version to tell which catalogue it has; an empty string
// tells it nothing, and back/openapi.yaml requires the member.
func TestGetVersion(t *testing.T) {
	if GetVersion() == "" {
		t.Error("GetVersion() is empty, want the version of the build")
	}
}

// The document is generated from the node registry, so every value it serves
// is compared with the registry of this build and not with a list written in
// the test: a service added to connectors must appear without touching this
// file.
func TestGenerateServicesMirrorsTheRegistry(t *testing.T) {
	registry := buildRegistry(t)
	services, err := GenerateServices()
	if err != nil {
		t.Fatalf("GenerateServices(): %v", err)
	}

	want := registry.Services()
	gotIDs := make([]string, len(services))
	for i, s := range services {
		gotIDs[i] = s.Id
	}
	wantIDs := make([]string, len(want))
	for i, s := range want {
		wantIDs[i] = s.ID
	}
	// Same services, in the order the registry sorts them (by id): a client
	// shows the catalogue in the order it receives it.
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("services = %v, want %v", gotIDs, wantIDs)
	}

	for i, s := range want {
		service := services[i]
		t.Run(s.ID, func(t *testing.T) {
			if service.Name != s.Name {
				t.Errorf("name = %q, want %q", service.Name, s.Name)
			}
			if service.Description != s.Description {
				t.Errorf("description = %q, want %q", service.Description, s.Description)
			}
			if string(service.Auth) != string(s.Auth) {
				t.Errorf("auth = %q, want %q", service.Auth, s.Auth)
			}

			nodes := registry.ServiceNodes(s.ID)
			gotTypes := make([]string, len(service.Nodes))
			for j, n := range service.Nodes {
				gotTypes[j] = n.Type
			}
			wantTypes := make([]string, len(nodes))
			for j, n := range nodes {
				wantTypes[j] = n.Definition().Type
			}
			// Every node of the service, only its own nodes, in the order the
			// registry sorts them.
			if !slices.Equal(gotTypes, wantTypes) {
				t.Fatalf("nodes = %v, want %v", gotTypes, wantTypes)
			}

			for j, n := range nodes {
				d := n.Definition()
				got := service.Nodes[j]
				t.Run(d.Type, func(t *testing.T) {
					if string(got.Kind) != string(d.Kind) {
						t.Errorf("kind = %q, want %q", got.Kind, d.Kind)
					}
					if got.Name != d.Name {
						t.Errorf("name = %q, want %q", got.Name, d.Name)
					}
					if got.Description != d.Description {
						t.Errorf("description = %q, want %q", got.Description, d.Description)
					}
					if !slices.Equal(got.Keys, d.Keys) {
						t.Errorf("keys = %v, want %v", got.Keys, d.Keys)
					}
					// The contract makes detection an action's member and
					// requires it absent for the other kinds: a reaction that
					// announces how it detects an event misleads the builder.
					switch {
					case d.Kind != node.KindAction:
						if got.Detection != nil {
							t.Errorf("detection = %q, want it absent for a %s", *got.Detection, d.Kind)
						}
					case got.Detection == nil:
						t.Errorf("detection is absent, want %q", d.Detection)
					case string(*got.Detection) != string(d.Detection):
						t.Errorf("detection = %q, want %q", *got.Detection, d.Detection)
					}

					if len(got.Params) != len(d.Params) {
						t.Fatalf("%d params, want %d", len(got.Params), len(d.Params))
					}
					for k, p := range d.Params {
						param := got.Params[k]
						if param.Name != p.Name {
							t.Errorf("param %d: name = %q, want %q", k, param.Name, p.Name)
						}
						if string(param.Type) != string(p.Type) {
							t.Errorf("param %q: type = %q, want %q", p.Name, param.Type, p.Type)
						}
						if param.Required != p.Required {
							t.Errorf("param %q: required = %t, want %t", p.Name, param.Required, p.Required)
						}
						// A parameter served as public is typed in clear in the
						// builder and printed in the administration views.
						if param.Secret != p.Secret {
							t.Errorf("param %q: secret = %t, want %t", p.Name, param.Secret, p.Secret)
						}
						if param.Description != p.Description {
							t.Errorf("param %q: description = %q, want %q", p.Name, param.Description, p.Description)
						}
						// Free text has no options member at all, never an
						// empty list, which would offer the builder no choice.
						// A parameter the builder offers nothing for has no
						// picker member at all, never an empty one.
						switch {
						case p.Picker == "":
							if param.Picker != nil {
								t.Errorf("param %q: picker = %q, want it absent", p.Name, *param.Picker)
							}
						case param.Picker == nil:
							t.Errorf("param %q: picker is absent, want %q", p.Name, p.Picker)
						case string(*param.Picker) != p.Picker:
							t.Errorf("param %q: picker = %q, want %q", p.Name, *param.Picker, p.Picker)
						}
						switch {
						case p.Options == nil:
							if param.Options != nil {
								t.Errorf("param %q: options = %v, want them absent", p.Name, *param.Options)
							}
						case param.Options == nil:
							t.Errorf("param %q: options are absent, want %v", p.Name, p.Options)
						case !slices.Equal(*param.Options, p.Options):
							t.Errorf("param %q: options = %v, want %v", p.Name, *param.Options, p.Options)
						}
					}
				})
			}
		})
	}
}

// Walks the JSON the services member of the document holds, against the
// objects of the About schema of back/openapi.yaml. Checked on the bytes and
// not on the Go values, because a nil slice is served as null: the contract
// declares arrays, and a client walks them without a null check.
func TestGenerateServicesJSON(t *testing.T) {
	for _, raw := range array(t, "services", servicesJSON(t)) {
		service := object(t, "a service", raw)
		id := member(t, "a service", service, "id")
		t.Run(id, func(t *testing.T) {
			checkKeys(t, "service", service, serviceKeys)

			for _, raw := range array(t, "nodes", service["nodes"]) {
				n := object(t, "a node", raw)
				typeID := member(t, "a node", n, "type")
				t.Run(typeID, func(t *testing.T) {
					want := nodeKeys
					if member(t, typeID, n, "kind") == string(node.KindAction) {
						want = append(slices.Clone(nodeKeys), "detection")
					}
					checkKeys(t, "node", n, want)

					array(t, "keys", n["keys"])
					for _, raw := range array(t, "params", n["params"]) {
						param := object(t, "a param", raw)
						t.Run(member(t, "a param", param, "name"), func(t *testing.T) {
							want := paramKeys
							// options is absent for free text; when present, it
							// is a list that offers at least one value.
							if raw, ok := param["options"]; ok {
								want = append(slices.Clone(want), "options")
								if len(array(t, "options", raw)) == 0 {
									t.Error("options is an empty list, want it absent")
								}
							}
							// picker is absent when the builder offers nothing; when
							// present, it is a value of the contract.
							if _, ok := param["picker"]; ok {
								want = append(slices.Clone(want), "picker")
								if !slices.Contains(pickers, member(t, "a param", param, "picker")) {
									t.Errorf("picker is %s, want one of %v", param["picker"], pickers)
								}
							}
							checkKeys(t, "param", param, want)
						})
					}
				})
			}
		})
	}
}

// Nothing in the document may come from a map walk: two calls of the same
// build serve the same bytes, otherwise a client and a cache see the catalogue
// reordered for no reason.
func TestGenerateServicesIsStable(t *testing.T) {
	first, second := servicesJSON(t), servicesJSON(t)
	if string(first) != string(second) {
		t.Errorf("two calls serve different documents:\n%s\n%s", first, second)
	}
}

// servicesJSON returns the JSON of GenerateServices: the value the services
// member of the document holds.
func servicesJSON(t *testing.T) json.RawMessage {
	t.Helper()

	services, err := GenerateServices()
	if err != nil {
		t.Fatalf("GenerateServices(): %v", err)
	}
	raw, err := json.Marshal(services)
	if err != nil {
		t.Fatalf("marshal the services: %v", err)
	}
	return raw
}

// buildRegistry returns the registry of this build, the source every value of
// the document is generated from.
func buildRegistry(t *testing.T) *node.Registry {
	t.Helper()

	registry, err := connectors.Registry()
	if err != nil {
		t.Fatalf("connectors.Registry(): %v", err)
	}
	return registry
}

// array fails t unless raw is a JSON array, and returns its items. An absent
// or null member is reported as such: the contract requires an array, empty
// when there is nothing in it.
func array(t *testing.T, name string, raw json.RawMessage) []json.RawMessage {
	t.Helper()

	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatalf("%s = %s, want an array, empty when the build has nothing to put in it: %v", name, raw, err)
	}
	if items == nil {
		t.Fatalf("%s is served as null, want an array, empty when the build has nothing to put in it", name)
	}
	return items
}

// object fails t unless raw is a JSON object, and returns its members.
func object(t *testing.T, name string, raw json.RawMessage) map[string]json.RawMessage {
	t.Helper()

	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatalf("%s = %s, want an object: %v", name, raw, err)
	}
	return members
}

// member returns the string held by the member name of obj, failing t when it
// is absent or is not a string.
func member(t *testing.T, name string, obj map[string]json.RawMessage, key string) string {
	t.Helper()

	var value string
	if err := json.Unmarshal(obj[key], &value); err != nil {
		t.Fatalf("%s: %s = %s, want a string: %v", name, key, obj[key], err)
	}
	return value
}

// checkKeys fails t unless obj holds exactly the members want: a missing one
// breaks a client that reads it, and one the contract does not describe is a
// member no client knows about.
func checkKeys(t *testing.T, name string, obj map[string]json.RawMessage, want []string) {
	t.Helper()

	got := make([]string, 0, len(obj))
	for key := range obj {
		got = append(got, key)
	}
	slices.Sort(got)
	if sorted := slices.Sorted(slices.Values(want)); !slices.Equal(got, sorted) {
		t.Errorf("%s holds the members %v, want %v", name, got, sorted)
	}
}
