package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/msabatino/sre-slo-toolkit/pkg/config"
	"github.com/msabatino/sre-slo-toolkit/pkg/datasource"
	"github.com/msabatino/sre-slo-toolkit/pkg/slo"
)

var (
	configFile string
	outputFmt  string
)

func main() {
	root := &cobra.Command{
		Use:   "slo-engine",
		Short: "SLO compliance engine — evaluates SLOs from Prometheus or Datadog",
	}

	root.PersistentFlags().StringVarP(&configFile, "config", "c", "slos.yaml", "path to SLO config file")
	root.PersistentFlags().StringVarP(&outputFmt, "output", "o", "table", "output format: table | json")

	root.AddCommand(checkCmd(), budgetCmd(), alertsCmd())

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func checkCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Evaluate all SLOs and print compliance status",
		RunE: func(cmd *cobra.Command, args []string) error {
			defs, calc, err := loadConfig()
			if err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()

			results, errs := calc.EvaluateAll(ctx, defs)

			if outputFmt == "json" {
				return printJSON(results)
			}

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tTARGET\tCURRENT SLI\tBUDGET REMAINING\tBURN RATE\tSTATUS")

			for i, r := range results {
				if errs[i] != nil {
					fmt.Fprintf(w, "%s\t-\tERROR: %v\n", defs[i].Name, errs[i])
					continue
				}
				status := "OK"
				if !r.Compliant {
					status = "BREACHED"
				} else if r.ErrorBudget.BurnRate > 2 {
					status = "WARNING"
				}
				fmt.Fprintf(w, "%s\t%.3f%%\t%.4f%%\t%.1f%%\t%.2fx\t%s\n",
					r.Definition.Name,
					r.Definition.Target*100,
					r.SLIResult.Value*100,
					r.ErrorBudget.RemainingPercent(),
					r.ErrorBudget.BurnRate,
					status,
				)
			}
			return w.Flush()
		},
	}
}

func budgetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "budget",
		Short: "Show detailed error budget breakdown for each SLO",
		RunE: func(cmd *cobra.Command, args []string) error {
			defs, calc, err := loadConfig()
			if err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()

			results, errs := calc.EvaluateAll(ctx, defs)

			if outputFmt == "json" {
				return printJSON(results)
			}

			for i, r := range results {
				if errs[i] != nil {
					fmt.Printf("%-30s  ERROR: %v\n", defs[i].Name, errs[i])
					continue
				}
				eb := r.ErrorBudget
				fmt.Printf("\n=== %s ===\n", r.Definition.Name)
				fmt.Printf("  Target:             %.3f%%\n", r.Definition.Target*100)
				fmt.Printf("  Current SLI:        %.4f%%\n", r.SLIResult.Value*100)
				fmt.Printf("  Error rate:         %.4f%%\n", eb.ErrorRate*100)
				fmt.Printf("  Allowed error rate: %.4f%%\n", eb.AllowedErrorRate*100)
				fmt.Printf("  Budget consumed:    %.1f%%\n", eb.ConsumedFraction*100)
				fmt.Printf("  Budget remaining:   %.1f min\n", eb.RemainingMinutes)
				fmt.Printf("  Burn rate:          %.2fx\n", eb.BurnRate)
				if eb.TTD > 0 {
					fmt.Printf("  Time to depletion:  %s\n", formatDuration(eb.TTD))
				} else {
					fmt.Printf("  Time to depletion:  budget exhausted\n")
				}
			}
			return nil
		},
	}
}

func alertsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "alerts",
		Short: "Show which burn-rate alerts are currently firing",
		RunE: func(cmd *cobra.Command, args []string) error {
			defs, calc, err := loadConfig()
			if err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()

			results, errs := calc.EvaluateAll(ctx, defs)

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "SLO\tSEVERITY\tBURN RATE\tTHRESHOLD\tFIRING")

			for i, r := range results {
				if errs[i] != nil {
					continue
				}
				for _, threshold := range r.Definition.Alerts.BurnRates {
					firing := r.ErrorBudget.BurnRate > threshold.Threshold
					fmt.Fprintf(w, "%s\t%s\t%.2fx\t%.1fx\t%v\n",
						r.Definition.Name,
						threshold.Severity,
						r.ErrorBudget.BurnRate,
						threshold.Threshold,
						firing,
					)
				}
			}
			return w.Flush()
		},
	}
}

func loadConfig() ([]*slo.Definition, *slo.Calculator, error) {
	cfg, err := config.Load(configFile)
	if err != nil {
		return nil, nil, fmt.Errorf("load config: %w", err)
	}

	defs, err := cfg.ToDefinitions()
	if err != nil {
		return nil, nil, fmt.Errorf("parse definitions: %w", err)
	}

	if len(defs) == 0 {
		return nil, nil, fmt.Errorf("no SLOs found in %s", configFile)
	}

	// Use the first SLO's datasource — a production implementation would
	// build a per-SLO datasource map.
	var ds datasource.Datasource
	first := defs[0].Datasource
	switch first.Type {
	case "prometheus":
		ds = datasource.NewPrometheus(first.URL)
	case "datadog":
		ds = datasource.NewDatadog(first.APIKey, first.APPKey, "")
	default:
		return nil, nil, fmt.Errorf("unknown datasource type %q", first.Type)
	}

	return defs, slo.NewCalculator(ds), nil
}

func printJSON(v interface{}) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func formatDuration(d time.Duration) string {
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 24 {
		return fmt.Sprintf("%dd %dh", h/24, h%24)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}
