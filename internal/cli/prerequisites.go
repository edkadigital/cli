package cli

import (
	"fmt"
	"net/url"

	"github.com/edkadigital/cli/internal/api"
	"github.com/edkadigital/cli/internal/ui"
	"github.com/spf13/cobra"
)

// Planning only reads state. A check prints the same plan before returning a
// non-zero exit status, so scripts keep the details and never need to parse UI.
func (a *App) readPlan(cmd *cobra.Command, path string, query url.Values, check bool) error {
	response, err := a.request(cmd.Context(), "GET", path, query, nil)
	if err != nil {
		return err
	}
	value, err := api.Data(response.Body)
	if err != nil {
		return err
	}
	plan, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("unexpected prerequisite plan")
	}
	proceed, hasSteps := plan["canProceed"].(bool)
	if hasSteps {
		rows, valid := records(plan["steps"])
		if !valid || plan["steps"] == nil {
			return fmt.Errorf("invalid prerequisite steps")
		}
		if a.output == "table" {
			summary := "Setup required"
			if proceed {
				summary = "Can proceed"
			}
			if plan["ready"] == true {
				summary = "Ready"
			}
			if _, err = fmt.Fprintln(a.Out, summary); err != nil {
				return err
			}
			if len(rows) > 0 {
				err = ui.Table(a.Out, []ui.Column{ui.Field("REQUIREMENT", "name"), ui.Field("STATUS", "status"), ui.Field("DETAIL", "message")}, rows, a.color)
			}
		} else {
			err = a.render(response)
		}
	} else {
		switch text(plan, "status") {
		case "ready":
			proceed = true
		case "install", "retry", "waiting", "blocked":
		default:
			return fmt.Errorf("unexpected prerequisite status")
		}
		err = a.render(response)
	}
	if err != nil {
		return err
	}
	if check && !proceed {
		return &ExitError{Code: 1}
	}
	return nil
}

func (a *App) appPlanCommand() *cobra.Command {
	var route string
	var check bool
	plan := &cobra.Command{
		Use: "plan <app>", Short: "Check a catalog app's installation requirements",
		Long:    "Check add-ons and required database installations without installing anything.\nUse --ingress-class to include a traffic class and its domains. Add-ons marked\ninstall are handled by apps install. The plan does not validate app settings.",
		Example: "  edka apps plan umami --cluster production\n  edka apps plan n8n --ingress-class eg --check --json",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cluster, err := a.clusterID(cmd.Context())
			if err != nil {
				return err
			}
			app, err := a.resolveCatalogApp(cmd.Context(), cmd, cluster, args[0])
			if err != nil {
				return err
			}
			id, err := safeID(app.ID)
			if err != nil {
				return err
			}
			query := url.Values{}
			if route != "" {
				query.Set("ingress_class", route)
			}
			return a.readPlan(cmd, "/api/clusters/"+cluster+"/deployment-prerequisites/apps/"+id, query, check)
		},
	}
	plan.Flags().StringVar(&route, "ingress-class", "", "Include the named traffic class and domains")
	plan.Flags().BoolVar(&check, "check", false, "Exit with 1 when setup is required before installation")
	return plan
}

func (a *App) previewPlanCommand() *cobra.Command {
	var check bool
	plan := &cobra.Command{
		Use: "plan [deployment]", Short: "Check the registry, traffic class and wildcard HTTPS for previews",
		Long: "Check the requirements of a Git deployment's pull request previews without\nenabling them. Uses the selected wildcard and its last certificate check.",
		Args: cobra.MaximumNArgs(1), Example: "  edka previews plan api\n  edka previews plan --check --json",
		RunE: func(cmd *cobra.Command, args []string) error {
			deployment, _, err := a.previewDeployment(cmd.Context(), argument(args))
			if err != nil {
				return err
			}
			id, err := safeID(deployment.ID)
			if err != nil {
				return err
			}
			return previewSourceError(deployment.Name, a.readPlan(cmd, "/api/deployments/"+id+"/preview-prerequisites", nil, check))
		},
	}
	plan.Flags().BoolVar(&check, "check", false, "Exit with 1 when preview setup is incomplete")
	return plan
}

func (a *App) deploymentPlanCommand() *cobra.Command {
	var check bool
	plan := &cobra.Command{
		Use: "plan <gateway|registry>", Short: "Inspect the public gateway or in-cluster build registry",
		Long:      "Read setup requirements for Envoy Gateway or Zot in the selected cluster.\nThis does not provision infrastructure. Use --json to see storage choices,\naddress prices and the other fields returned by the API.",
		Example:   "  edka deployments plan gateway --cluster production\n  edka deployments plan registry --check --json",
		ValidArgs: []string{"gateway", "registry"}, Args: cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			cluster, err := a.clusterID(cmd.Context())
			if err != nil {
				return err
			}
			return a.readPlan(cmd, "/api/clusters/"+cluster+"/deployment-prerequisites/"+args[0], nil, check)
		},
	}
	plan.Flags().BoolVar(&check, "check", false, "Exit with 1 unless the component is ready")
	return plan
}
