package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestAppPlan(t *testing.T) {
	server, requests := fakeAPI(t, map[string]string{
		"GET /api/clusters":                                         `{"data":[{"id":"c1","name":"prod"}]}`,
		"GET /api/clusters/c1/apps/catalog":                         whiteboardCatalog,
		"GET /api/clusters/c1/deployment-prerequisites/apps/cat-wb": `{"data":{"canProceed":true,"ready":false,"steps":[{"name":"metrics-server","status":"install","message":"Installed with app."}]}}`,
	})
	args := []string{"apps", "plan", "whiteboard", "--cluster", "prod", "--ingress-class", "eg", "--check"}
	out, _, err := execute(t, server.URL, args...)
	if err != nil || !strings.Contains(out, "metrics-server") || !strings.Contains(out, "Can proceed") {
		t.Fatal(out, *requests, err)
	}
	out, _, err = execute(t, server.URL, append(args, "--json")...)
	if err != nil || !json.Valid([]byte(out)) || !strings.Contains(out, "canProceed") {
		t.Fatal(out, err)
	}
	if !strings.HasSuffix((*requests)[len(*requests)-1], "/cat-wb?ingress_class=eg") {
		t.Fatal(*requests)
	}
	for _, request := range *requests {
		if !strings.HasPrefix(request, "GET ") {
			t.Fatal(request)
		}
	}
}

func TestPreviewPlan(t *testing.T) {
	server, requests := fakeAPI(t, map[string]string{
		"GET /api/deployments":                          previewFixtures["GET /api/deployments"],
		"GET /api/deployments/d1/preview-prerequisites": `{"data":{"ready":false,"canProceed":false,"steps":[{"name":"Wildcard HTTPS","status":"waiting","message":"Pending."}]}}`,
	})
	out, _, err := execute(t, server.URL, "previews", "plan", "--deployment", "api", "--json", "--check")
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 1 || !json.Valid([]byte(out)) || !strings.Contains(out, "Wildcard HTTPS") {
		t.Fatal(out, *requests, err)
	}
	out, _, err = execute(t, server.URL, "previews", "plan", "api")
	if err != nil || !strings.Contains(out, "Setup required") {
		t.Fatal(out, err)
	}
	if _, _, err = execute(t, server.URL, "previews", "plan", "worker"); err == nil || !strings.Contains(err.Error(), "image deployment") {
		t.Fatal(err)
	}
}

func TestPreviewPlanWhenSourceIsMissing(t *testing.T) {
	for _, test := range []struct{ body, want string }{
		{`404 {"message":"GitHub deployment not found"}`, "cron is an image deployment"},
		{`404 {"error":"GitHub deployment not found"}`, "cron is an image deployment"},
		{`404 {"message":"Cluster not found"}`, "Cluster not found"},
	} {
		server, _ := fakeAPI(t, map[string]string{
			"GET /api/deployments":                          previewFixtures["GET /api/deployments"],
			"GET /api/deployments/d3/preview-prerequisites": test.body,
		})
		out, _, err := execute(t, server.URL, "previews", "plan", "cron", "--json")
		if err == nil || !strings.Contains(err.Error(), test.want) || out != "" {
			t.Fatal(out, err)
		}
	}
}

func TestDeploymentPlan(t *testing.T) {
	server, requests := fakeAPI(t, map[string]string{
		"GET /api/clusters": `{"data":[{"id":"c1","name":"prod"}]}`,
		"GET /api/clusters/c1/deployment-prerequisites/gateway":  `{"status":"ready"}`,
		"GET /api/clusters/c1/deployment-prerequisites/registry": `{"status":"install","dependencies":["cert-manager"]}`,
	})
	out, _, err := execute(t, server.URL, "deployments", "plan", "gateway", "--cluster", "prod", "--check")
	if err != nil || !strings.Contains(out, "ready") {
		t.Fatal(out, *requests, err)
	}
	out, _, err = execute(t, server.URL, "deployments", "plan", "registry", "--cluster", "prod", "--json")
	if err != nil || !strings.Contains(out, "cert-manager") {
		t.Fatal(out, *requests, err)
	}
	if _, _, err = execute(t, server.URL, "deployments", "plan", "other", "--cluster", "prod"); err == nil {
		t.Fatal("invalid component accepted")
	}
}
