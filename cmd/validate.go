package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

func newValidateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Validates the orbit.yaml configuration without running tasks",
		Long: `Parses the orbit.yaml file, validates task definitions, and ensures the dependency graph (DAG) has no cycles or missing dependencies.
Keys that Orbit does not know are reported as errors.`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			_, path, _, err := locate()
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			p, err := loadPipeline(data)
			if err != nil {
				return err
			}
			if len(p.cfg.Unknown) > 0 {
				lines := make([]string, len(p.cfg.Unknown))
				for i, u := range p.cfg.Unknown {
					lines[i] = "  " + u.String()
				}
				return fmt.Errorf("%s has unknown keys:\n%s", path, strings.Join(lines, "\n"))
			}
			fmt.Println("[V] orbit.yaml is perfectly valid! No cycles or missing dependencies detected.")
			return nil
		},
	}
}
