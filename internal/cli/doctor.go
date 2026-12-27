package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/DIGYSKY/virtualfleet/internal/doctor"
	"github.com/DIGYSKY/virtualfleet/internal/setup"
)

// serviceAccount is the one that the package makes.
const serviceAccount = "virtualfleet"

var errDoctor = errors.New("VirtualFleet does not work on this node: see what is marked with ✗")

func newDoctorCommand() *cobra.Command {
	var out output
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check what this node has for VirtualFleet, and say how to add the rest",
		Long: "Look at the virtualization, Docker, libvirt, the firewall, the rights and the ports of this node. Nothing changes.\n" +
			"Without root, some checks only say that they do not know. The exit code is 1 when VirtualFleet itself cannot work.",
		Example: "  sudo vfctl doctor\n  sudo vfctl doctor -o json",
		Args:    usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			node, closing, err := doctor.This()
			if err != nil {
				return err
			}
			defer closing()
			checks := doctor.Run(cmd.Context(), node, installed(node))
			answer := struct {
				Checks []doctor.Check `json:"checks"`
			}{checks}
			if err := out.print(cmd.OutOrStdout(), answer, func(w io.Writer) { showChecks(w, checks) }); err != nil {
				return err
			}
			if doctor.Worst(checks) == doctor.Problem {
				return errDoctor
			}
			return nil
		},
	}
	out.addFlag(cmd)
	return cmd
}

func installed(n doctor.Node) doctor.Options {
	return doctor.Options{Account: serviceAccount, Listen: setup.Listen(n.Files), StateDir: defaultStateDir}
}

func showChecks(w io.Writer, checks []doctor.Check) {
	marks := map[doctor.Status]string{doctor.OK: "✓", doctor.Unknown: "?", doctor.Warning: "!", doctor.Problem: "✗"}
	for _, c := range checks {
		line := marks[c.Status] + " " + c.Title
		if c.Detail != "" {
			line += ": " + clean(c.Detail)
		}
		_, _ = fmt.Fprintln(w, line)
		for _, fix := range c.Fix {
			_, _ = fmt.Fprintln(w, "    → "+clean(fix))
		}
	}
}

func isRoot() bool { return os.Geteuid() == 0 }

func names(list []string) string { return strings.Join(list, " ") }
