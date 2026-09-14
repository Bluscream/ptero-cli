package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"runtime"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"pterocli.local/ptero/internal/config"
	"pterocli.local/ptero/internal/ptero"
)

// adminCommand groups everything that needs the Application (administrator)
// key, so the credential boundary is visible in the command tree rather than
// hidden inside individual subcommands.
func adminCommand(o *options) *cobra.Command {
	root := &cobra.Command{
		Use:     "admin",
		Aliases: []string{"app"},
		Short:   "Panel-wide administration (requires an Application API key)",
		Long: "Panel-wide administration.\n\n" +
			"Every command here uses the Application API key, which is administrator-scoped\n" +
			"and reaches every server, user and node on the panel — not only the servers\n" +
			"your Client key can see. Create one at <panel>/admin/api and set PTERO_API_KEY.",
	}

	servers := &cobra.Command{
		Use: "servers", Aliases: []string{"ls"}, Short: "List every server on the panel", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := o.client()
			if err != nil {
				return err
			}
			ss, err := c.AppServers(cmd.Context())
			if err != nil {
				return err
			}
			return o.emit(cmd, ss, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "ID\tIDENTIFIER\tNAME\tOWNER\tMEMORY\tSUSPENDED")
				for _, s := range ss {
					fmt.Fprintf(t, "%d\t%s\t%s\t%d\t%d MiB\t%t\n",
						s.ID, s.Identifier, s.Name, s.User, s.Limits.Memory, s.Suspended)
				}
				t.Flush()
			})
		},
	}

	users := &cobra.Command{
		Use: "users", Short: "List panel users", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := o.client()
			if err != nil {
				return err
			}
			us, err := c.Users(cmd.Context())
			if err != nil {
				return err
			}
			return o.emit(cmd, us, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "ID\tUSERNAME\tEMAIL\tADMIN\t2FA\tCREATED")
				for _, u := range us {
					fmt.Fprintf(t, "%d\t%s\t%s\t%t\t%t\t%s\n",
						u.ID, u.Username, u.Email, u.RootAdmin, u.TwoFactor, u.CreatedAt)
				}
				t.Flush()
			})
		},
	}

	nodes := &cobra.Command{
		Use: "nodes", Short: "List nodes", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := o.client()
			if err != nil {
				return err
			}
			ns, err := c.Nodes(cmd.Context())
			if err != nil {
				return err
			}
			return o.emit(cmd, ns, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "ID\tNAME\tFQDN\tMEMORY\tDISK\tMAINTENANCE")
				for _, n := range ns {
					fmt.Fprintf(t, "%d\t%s\t%s\t%d MiB\t%d MiB\t%t\n",
						n.ID, n.Name, n.FQDN, n.Memory, n.Disk, n.MaintenanceMode)
				}
				t.Flush()
			})
		},
	}

	locations := &cobra.Command{
		Use: "locations", Short: "List locations", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := o.client()
			if err != nil {
				return err
			}
			ls, err := c.Locations(cmd.Context())
			if err != nil {
				return err
			}
			return o.emit(cmd, ls, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "ID\tSHORT\tLONG")
				for _, l := range ls {
					fmt.Fprintf(t, "%d\t%s\t%s\n", l.ID, l.Short, l.Long)
				}
				t.Flush()
			})
		},
	}

	nests := &cobra.Command{
		Use: "nests", Short: "List nests", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := o.client()
			if err != nil {
				return err
			}
			ns, err := c.Nests(cmd.Context())
			if err != nil {
				return err
			}
			return o.emit(cmd, ns, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "ID\tNAME\tAUTHOR\tDESCRIPTION")
				for _, n := range ns {
					fmt.Fprintf(t, "%d\t%s\t%s\t%s\n", n.ID, n.Name, n.Author, n.Description)
				}
				t.Flush()
			})
		},
	}

	eggs := &cobra.Command{
		Use: "eggs NEST_ID", Short: "List a nest's eggs", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := o.client()
			if err != nil {
				return err
			}
			n, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("nest ID must be a number, got %q", args[0])
			}
			es, err := c.Eggs(cmd.Context(), n)
			if err != nil {
				return err
			}
			return o.emit(cmd, es, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "ID\tNAME\tDOCKER IMAGE")
				for _, e := range es {
					fmt.Fprintf(t, "%d\t%s\t%s\n", e.ID, e.Name, e.DockerImage)
				}
				t.Flush()
			})
		},
	}

	var memory, swap, disk, io_, cpu, databases, allocations, backups int
	limits := &cobra.Command{
		Use:   "limits [SERVER]",
		Short: "View or change a server's resource limits",
		Long: "View or change a server's resource limits.\n\n" +
			"The panel replaces the whole build object, so current values are read first\n" +
			"and only the flags you pass are changed.",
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
			cur, err := c.AppServerByIdentifier(cmd.Context(), id)
			if err != nil {
				return err
			}

			spec := ptero.BuildSpec{}
			touched := false
			for _, f := range []struct {
				name string
				val  *int
				dst  **int
			}{
				{"memory", &memory, &spec.Memory}, {"swap", &swap, &spec.Swap},
				{"disk", &disk, &spec.Disk}, {"io", &io_, &spec.IO}, {"cpu", &cpu, &spec.CPU},
				{"databases", &databases, &spec.Databases},
				{"allocations", &allocations, &spec.Allocations},
				{"backups", &backups, &spec.Backups},
			} {
				if cmd.Flags().Changed(f.name) {
					*f.dst = f.val
					touched = true
				}
			}

			if !touched {
				return o.emit(cmd, cur, func(w io.Writer) {
					t := tw(w)
					fmt.Fprintf(t, "Server\t%s (id %d)\n", cur.Identifier, cur.ID)
					fmt.Fprintf(t, "Memory\t%d MiB\n", cur.Limits.Memory)
					fmt.Fprintf(t, "Swap\t%d MiB\n", cur.Limits.Swap)
					fmt.Fprintf(t, "Disk\t%d MiB\n", cur.Limits.Disk)
					fmt.Fprintf(t, "CPU\t%d%%\n", cur.Limits.CPU)
					fmt.Fprintf(t, "IO\t%d\n", cur.Limits.IO)
					fmt.Fprintf(t, "Databases\t%d\n", cur.FeatureLimits.Databases)
					fmt.Fprintf(t, "Allocations\t%d\n", cur.FeatureLimits.Allocations)
					fmt.Fprintf(t, "Backups\t%d\n", cur.FeatureLimits.Backups)
					t.Flush()
				})
			}

			if err := c.UpdateBuild(cmd.Context(), cur.ID, cur, spec); err != nil {
				return err
			}
			updated, err := c.AppServerByIdentifier(cmd.Context(), id)
			if err != nil {
				return err
			}
			return o.print(cmd, updated)
		},
	}
	limits.Flags().IntVar(&memory, "memory", 0, "Memory limit in MiB (0 = unlimited)")
	limits.Flags().IntVar(&swap, "swap", 0, "Swap in MiB (-1 = unlimited)")
	limits.Flags().IntVar(&disk, "disk", 0, "Disk limit in MiB")
	limits.Flags().IntVar(&io_, "io", 500, "Block IO weight, 10-1000")
	limits.Flags().IntVar(&cpu, "cpu", 0, "CPU limit in percent (0 = unlimited)")
	limits.Flags().IntVar(&databases, "databases", 0, "Maximum databases")
	limits.Flags().IntVar(&allocations, "allocations", 0, "Maximum allocations")
	limits.Flags().IntVar(&backups, "backups", 0, "Maximum backups")

	suspend := &cobra.Command{
		Use: "suspend [SERVER]", Short: "Suspend a server", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return setSuspend(o, cmd, args, true) },
	}
	unsuspend := &cobra.Command{
		Use: "unsuspend [SERVER]", Short: "Unsuspend a server", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return setSuspend(o, cmd, args, false) },
	}

	root.AddCommand(servers, users, nodes, locations, nests, eggs, limits, suspend, unsuspend)
	return root
}

func setSuspend(o *options, cmd *cobra.Command, args []string, suspend bool) error {
	c, s, err := o.client()
	if err != nil {
		return err
	}
	id, err := o.target(cmd, c, s, args)
	if err != nil {
		return err
	}
	sv, err := c.AppServerByIdentifier(cmd.Context(), id)
	if err != nil {
		return err
	}
	verb := "Unsuspend"
	if suspend {
		verb = "Suspend"
		if err := o.confirm(cmd, fmt.Sprintf("Suspend %s? It will stop and its owner loses access.", id)); err != nil {
			return err
		}
	}
	if err := c.Suspend(cmd.Context(), sv.ID, suspend); err != nil {
		return err
	}
	return o.print(cmd, map[string]any{"server": id, "action": strings.ToLower(verb) + "ed"})
}

// --- raw API ----------------------------------------------------------------

func apiCommand(o *options) *cobra.Command {
	var method, data, apiType string
	var params []string

	c := &cobra.Command{
		Use:   "api PATH",
		Short: "Call any panel endpoint directly",
		Long: "Call any panel endpoint directly.\n\n" +
			"PATH is relative to the chosen API, so 'servers/abc123/resources' becomes\n" +
			"/api/client/servers/abc123/resources. Use --api application for admin endpoints.",
		Example: "  pterocli api servers\n" +
			"  pterocli api servers/abc123/resources\n" +
			"  pterocli api --api application nodes\n" +
			"  pterocli api -X POST servers/abc123/power -d '{\"signal\":\"restart\"}'",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, _, err := o.client()
			if err != nil {
				return err
			}
			var api ptero.API
			switch apiType {
			case "client":
				api = ptero.ClientAPI
			case "application", "admin", "app":
				api = ptero.AppAPI
			default:
				return fmt.Errorf("--api must be client or application, got %q", apiType)
			}

			q := url.Values{}
			for _, p := range params {
				k, v, ok := strings.Cut(p, "=")
				if !ok || k == "" {
					return fmt.Errorf("parameters must be NAME=VALUE, got %q", p)
				}
				q.Add(k, v)
			}

			body, err := bodyInput(cmd, data)
			if err != nil {
				return err
			}
			if len(body) > 0 && !json.Valid(body) {
				return fmt.Errorf("request body must be valid JSON")
			}

			path := "api/" + string(api) + "/" + strings.TrimPrefix(args[0], "/")
			var payload any
			if len(body) > 0 {
				payload = body
			}
			b, err := cl.Do(cmd.Context(), api, method, path, q, payload)
			if err != nil {
				return err
			}
			if o.format == "table" {
				o.format = "json"
			}
			return o.printBytes(cmd, b)
		},
	}
	c.Flags().StringVarP(&method, "method", "X", "GET", "HTTP method")
	c.Flags().StringVarP(&data, "data", "d", "", "JSON body, @file, or - for stdin")
	c.Flags().StringVar(&apiType, "api", "client", "Which API: client or application")
	c.Flags().StringArrayVarP(&params, "param", "p", nil, "Query parameter NAME=VALUE")
	return c
}

// --- config and diagnostics -------------------------------------------------

func configCommand(o *options) *cobra.Command {
	root := &cobra.Command{Use: "config", Short: "Manage non-secret profiles; credentials stay in the environment or separate files"}

	root.AddCommand(&cobra.Command{
		Use: "init", Short: "Create a private example configuration", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, _, e := config.Paths()
			if e != nil {
				return e
			}
			if o.configPath != "" {
				p = o.configPath
			}
			if e := config.Init(p); e != nil {
				return e
			}
			return o.print(cmd, map[string]string{"config": p})
		},
	})

	root.AddCommand(&cobra.Command{
		Use: "show", Short: "Show effective non-secret settings", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, e := o.settings()
			if e != nil {
				return e
			}
			return o.print(cmd, map[string]any{
				"profile": s.ProfileName, "config": s.ConfigPath,
				"settings": s.Profile, "cache_dir": s.CacheDir,
			})
		},
	})
	return root
}

func doctorCommand(o *options) *cobra.Command {
	return &cobra.Command{
		Use: "doctor", Short: "Report configuration, credential presence and connectivity", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			out := map[string]any{
				"version":  Version,
				"platform": runtime.GOOS + "/" + runtime.GOARCH,
				"go":       runtime.Version(),
			}
			notes := []string{}

			s, err := o.settings()
			if err != nil {
				out["config_error"] = err.Error()
				notes = append(notes, "configuration could not be loaded")
				out["notes"] = notes
				return o.print(cmd, out)
			}
			out["profile"] = s.ProfileName
			out["config_path"] = s.ConfigPath
			out["panel_url"] = s.URL
			out["default_server"] = s.DefaultServer

			ct, _ := s.ClientToken()
			at, _ := s.AppToken()
			out["client_token_present"] = ct != ""
			out["app_token_present"] = at != ""
			if ct == "" {
				notes = append(notes, "no Client API key ("+s.ClientTokenEnv+"); most commands need one, from <panel>/account/api")
			}
			if at == "" {
				notes = append(notes, "no Application API key ("+s.AppTokenEnv+"); 'pterocli admin' needs one, from <panel>/admin/api")
			}
			if _, _, _, _, found := config.Legacy(); found {
				notes = append(notes, "reading credentials from the older ~/.config/ptero/config.json")
			}

			if ct != "" {
				c, _, err := o.client()
				if err == nil {
					if a, err := c.Account(cmd.Context()); err == nil {
						out["authenticated_as"] = a.Username
						out["administrator"] = a.Admin
						if servers, err := c.Servers(cmd.Context()); err == nil {
							out["visible_servers"] = len(servers)
						}
					} else {
						out["panel_error"] = err.Error()
						notes = append(notes, "the panel rejected the Client API key")
					}
				}
			}

			out["notes"] = notes
			return o.print(cmd, out)
		},
	}
}
