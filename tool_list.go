package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	gbuild "github.com/gopherjs/gopherjs/build"
)

func newListCommand() *cobra.Command {
	var tags string
	cmd := &cobra.Command{
		Use:   "list [packages]",
		Short: "list packages matching GopherJS build constraints",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				args = []string{"."}
			}

			pkgs, err := gbuild.NewBuildContext("", strings.Fields(tags)).Match(args)
			if err != nil {
				return fmt.Errorf("failed to expand patterns %v: %w", args, err)
			}
			for _, pkg := range pkgs {
				if pkg == "" {
					continue
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), pkg); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&tags, "tags", "", "a list of build tags to consider satisfied during the build")
	return cmd
}
