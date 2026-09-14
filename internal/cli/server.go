package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"pterocli.local/ptero/internal/ptero"
)

func tw(w io.Writer) *tabwriter.Writer { return tabwriter.NewWriter(w, 0, 0, 2, ' ', 0) }

func serverCommands(o *options) []*cobra.Command {
	list := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls", "servers"},
		Short:   "List servers this key can see",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := o.client()
			if err != nil {
				return err
			}
			servers, err := c.Servers(cmd.Context())
			if err != nil {
				return err
			}
			return o.emit(cmd, servers, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "ID\tNAME\tNODE\tMEMORY\tDISK\tSTATUS")
				for _, s := range servers {
					status := s.Status
					if status == "" {
						status = "installed"
					}
					if s.Suspended {
						status = "suspended"
					}
					if s.Installing {
						status = "installing"
					}
					fmt.Fprintf(t, "%s\t%s\t%s\t%d MiB\t%d MiB\t%s\n",
						s.Identifier, s.Name, s.Node, s.Limits.Memory, s.Limits.Disk, status)
				}
				t.Flush()
			})
		},
	}

	status := &cobra.Command{
		Use:   "status [SERVER]",
		Short: "Show power state and live resource usage",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, s, err := o.client()
			if err != nil {
				return err
			}
			id, err := o.target(cmd, c, s, args)
			if err != nil {
				return err
			}
			res, err := c.Resources(cmd.Context(), id)
			if err != nil {
				return err
			}
			return o.emit(cmd, res, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintf(t, "Server\t%s\n", id)
				fmt.Fprintf(t, "State\t%s\n", strings.ToUpper(res.State))
				fmt.Fprintf(t, "CPU\t%.1f%%\n", res.Usage.CPU)
				fmt.Fprintf(t, "Memory\t%s\n", humanBytes(res.Usage.Memory))
				fmt.Fprintf(t, "Disk\t%s\n", humanBytes(res.Usage.Disk))
				fmt.Fprintf(t, "Network\t%s in / %s out\n",
					humanBytes(res.Usage.NetRx), humanBytes(res.Usage.NetTx))
				if res.Usage.Uptime > 0 {
					fmt.Fprintf(t, "Uptime\t%s\n", (time.Duration(res.Usage.Uptime) * time.Millisecond).Round(time.Second))
				}
				t.Flush()
			})
		},
	}

	inspect := &cobra.Command{
		Use:   "inspect [SERVER]",
		Short: "Show full server detail, limits and connection information",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, s, err := o.client()
			if err != nil {
				return err
			}
			id, err := o.target(cmd, c, s, args)
			if err != nil {
				return err
			}
			sv, err := c.Server(cmd.Context(), id)
			if err != nil {
				return err
			}
			return o.emit(cmd, sv, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintf(t, "Identifier\t%s\n", sv.Identifier)
				fmt.Fprintf(t, "UUID\t%s\n", sv.UUID)
				fmt.Fprintf(t, "Name\t%s\n", sv.Name)
				fmt.Fprintf(t, "Node\t%s\n", sv.Node)
				if sv.Description != "" {
					fmt.Fprintf(t, "Description\t%s\n", sv.Description)
				}
				fmt.Fprintf(t, "Suspended\t%t\n", sv.Suspended)
				fmt.Fprintf(t, "Installing\t%t\n", sv.Installing)
				fmt.Fprintf(t, "Memory\t%d MiB\n", sv.Limits.Memory)
				fmt.Fprintf(t, "Disk\t%d MiB\n", sv.Limits.Disk)
				fmt.Fprintf(t, "CPU\t%d%%\n", sv.Limits.CPU)
				fmt.Fprintf(t, "Databases\t%d\n", sv.FeatureLimits.Databases)
				fmt.Fprintf(t, "Allocations\t%d\n", sv.FeatureLimits.Allocations)
				fmt.Fprintf(t, "Backups\t%d\n", sv.FeatureLimits.Backups)
				if sv.SFTPDetails.IP != "" {
					fmt.Fprintf(t, "SFTP\t%s:%d\n", sv.SFTPDetails.IP, sv.SFTPDetails.Port)
				}
				t.Flush()
			})
		},
	}

	var wait bool
	var waitTimeout time.Duration
	power := make([]*cobra.Command, 0, 4)
	for _, sig := range []string{"start", "stop", "restart", "kill"} {
		short := map[string]string{
			"start": "Start the server", "stop": "Gracefully stop the server",
			"restart": "Restart the server", "kill": "Force kill the server (may lose unsaved state)",
		}[sig]
		c := &cobra.Command{
			Use:   sig + " [SERVER]",
			Short: short,
			Args:  cobra.MaximumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cl, s, err := o.client()
				if err != nil {
					return err
				}
				id, err := o.target(cmd, cl, s, args)
				if err != nil {
					return err
				}
				if sig == "kill" {
					if err := o.confirm(cmd, fmt.Sprintf("Killing %s stops it immediately and may lose unsaved state.", id)); err != nil {
						return err
					}
				}
				if err := cl.Power(cmd.Context(), id, sig); err != nil {
					return err
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "Sent %s to %s.\n", sig, id)
				if !wait {
					return nil
				}
				return waitForState(cmd, cl, id, sig, waitTimeout)
			},
		}
		c.Flags().BoolVarP(&wait, "wait", "w", false, "Wait until the server reaches the expected state")
		c.Flags().DurationVar(&waitTimeout, "wait-timeout", 10*time.Minute, "How long to wait")
		power = append(power, c)
	}

	send := &cobra.Command{
		Use:     "cmd COMMAND...",
		Aliases: []string{"send", "console"},
		Short:   "Send a console command to the server",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, s, err := o.client()
			if err != nil {
				return err
			}
			id, err := o.target(cmd, c, s, nil)
			if err != nil {
				return err
			}
			if err := c.Command(cmd.Context(), id, strings.Join(args, " ")); err != nil {
				return err
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "Sent to %s.\n", id)
			return nil
		},
	}

	rename := &cobra.Command{
		Use:   "rename NAME [SERVER]",
		Short: "Rename the server",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, s, err := o.client()
			if err != nil {
				return err
			}
			id, err := o.target(cmd, c, s, args[1:])
			if err != nil {
				return err
			}
			if err := c.Rename(cmd.Context(), id, args[0]); err != nil {
				return err
			}
			return o.print(cmd, map[string]any{"server": id, "name": args[0]})
		},
	}

	reinstall := &cobra.Command{
		Use:   "reinstall [SERVER]",
		Short: "Reinstall the server from its egg",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, s, err := o.client()
			if err != nil {
				return err
			}
			id, err := o.target(cmd, c, s, args)
			if err != nil {
				return err
			}
			if err := o.confirm(cmd, fmt.Sprintf(
				"Reinstalling %s re-runs its egg install script. Files it manages may be overwritten.", id)); err != nil {
				return err
			}
			if err := c.Reinstall(cmd.Context(), id); err != nil {
				return err
			}
			return o.print(cmd, map[string]any{"server": id, "reinstall": "started"})
		},
	}

	var tail int
	logs := &cobra.Command{
		Use:   "logs [SERVER]",
		Short: "Show the tail of the server's latest log file",
		Long: "Show the tail of the server's latest log file.\n\n" +
			"Read from the file system rather than the console socket, so it shows what\n" +
			"the server wrote rather than only what has streamed since connecting.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, s, err := o.client()
			if err != nil {
				return err
			}
			id, err := o.target(cmd, c, s, args)
			if err != nil {
				return err
			}
			path, err := findLatestLog(cmd.Context(), c, id)
			if err != nil {
				return err
			}
			content, err := c.ReadFile(cmd.Context(), id, path)
			if err != nil {
				return err
			}
			lines := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
			if tail > 0 && len(lines) > tail {
				lines = lines[len(lines)-tail:]
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "── %s ──\n", path)
			_, err = fmt.Fprintln(cmd.OutOrStdout(), strings.Join(lines, "\n"))
			return err
		},
	}
	logs.Flags().IntVarP(&tail, "tail", "n", 100, "Number of trailing lines (0 for all)")

	out := []*cobra.Command{list, status, inspect, send, rename, reinstall, logs}
	return append(out, power...)
}

// findLatestLog looks in the conventional places a game server writes logs.
func findLatestLog(ctx context.Context, c *ptero.Client, id string) (string, error) {
	for _, dir := range []string{"/logs", "/log", "/"} {
		files, err := c.ListFiles(ctx, id, dir)
		if err != nil {
			continue
		}
		var newest ptero.FileObject
		for _, f := range files {
			if !f.IsFile || !strings.HasSuffix(strings.ToLower(f.Name), ".log") {
				continue
			}
			if newest.Name == "" || f.ModifiedAt > newest.ModifiedAt {
				newest = f
			}
		}
		if newest.Name != "" {
			return strings.TrimSuffix(dir, "/") + "/" + newest.Name, nil
		}
	}
	return "", fmt.Errorf("no .log file found in /logs, /log or / on %s; read one explicitly with 'pterocli files cat PATH'", id)
}

func waitForState(cmd *cobra.Command, c *ptero.Client, id, signal string, timeout time.Duration) error {
	want := map[string]string{"start": "running", "restart": "running", "stop": "offline", "kill": "offline"}[signal]
	deadline := time.Now().Add(timeout)
	last := ""
	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out after %s waiting for %s to be %s", timeout, id, want)
		}
		res, err := c.Resources(cmd.Context(), id)
		if err == nil {
			if res.State != last {
				fmt.Fprintf(cmd.ErrOrStderr(), "  %s\n", strings.ToUpper(res.State))
				last = res.State
			}
			if res.State == want {
				fmt.Fprintf(cmd.ErrOrStderr(), "%s is %s.\n", id, want)
				return nil
			}
		}
		select {
		case <-cmd.Context().Done():
			return cmd.Context().Err()
		case <-time.After(2 * time.Second):
		}
	}
}
