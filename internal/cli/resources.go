package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"pterocli.local/ptero/internal/ptero"
)

// withServer wires the common "resolve a client and a target server" preamble.
func (o *options) withServer(cmd *cobra.Command, args []string) (*ptero.Client, string, error) {
	c, s, err := o.client()
	if err != nil {
		return nil, "", err
	}
	id, err := o.target(cmd, c, s, args)
	return c, id, err
}

// --- files ------------------------------------------------------------------

func filesCommand(o *options) *cobra.Command {
	root := &cobra.Command{Use: "files", Aliases: []string{"f"}, Short: "Browse and edit files on the server"}

	ls := &cobra.Command{
		Use: "ls [DIR]", Aliases: []string{"list"}, Short: "List a directory", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			dir := "/"
			if len(args) > 0 {
				dir = args[0]
			}
			files, err := c.ListFiles(cmd.Context(), id, dir)
			if err != nil {
				return err
			}
			return o.emit(cmd, files, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "MODE\tSIZE\tMODIFIED\tNAME")
				for _, f := range files {
					name := f.Name
					if !f.IsFile {
						name += "/"
					}
					fmt.Fprintf(t, "%s\t%s\t%s\t%s\n", f.Mode, humanBytes(f.Size), f.ModifiedAt, name)
				}
				t.Flush()
			})
		},
	}

	cat := &cobra.Command{
		Use: "cat PATH", Short: "Print a file", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			b, err := c.ReadFile(cmd.Context(), id, args[0])
			if err != nil {
				return err
			}
			_, err = cmd.OutOrStdout().Write(b)
			return err
		},
	}

	var content string
	write := &cobra.Command{
		Use: "write PATH", Short: "Write a file from --content, a @file, or stdin", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			src := content
			if src == "" {
				src = "-"
			}
			b, err := bodyInput(cmd, src)
			if err != nil {
				return err
			}
			if err := c.WriteFile(cmd.Context(), id, args[0], b); err != nil {
				return err
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "Wrote %s to %s:%s\n", humanBytes(int64(len(b))), id, args[0])
			return nil
		},
	}
	write.Flags().StringVarP(&content, "content", "c", "", "Literal content, @file, or - for stdin")

	rm := &cobra.Command{
		Use: "rm PATH...", Aliases: []string{"delete"}, Short: "Delete files or directories", Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			root, files := splitRoot(args)
			if err := o.confirm(cmd, fmt.Sprintf("Delete %d path(s) under %s on %s? This cannot be undone.",
				len(files), root, id)); err != nil {
				return err
			}
			if err := c.DeleteFiles(cmd.Context(), id, root, files); err != nil {
				return err
			}
			return o.print(cmd, map[string]any{"deleted": files, "root": root})
		},
	}

	mv := &cobra.Command{
		Use: "mv FROM TO", Aliases: []string{"rename"}, Short: "Rename or move a file", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			err = c.RenameFiles(cmd.Context(), id, "/", []ptero.RenamePair{{From: args[0], To: args[1]}})
			if err != nil {
				return err
			}
			return o.print(cmd, map[string]string{"from": args[0], "to": args[1]})
		},
	}

	cp := &cobra.Command{
		Use: "cp PATH", Aliases: []string{"copy"}, Short: "Copy a file beside itself", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			if err := c.CopyFile(cmd.Context(), id, args[0]); err != nil {
				return err
			}
			return o.print(cmd, map[string]string{"copied": args[0]})
		},
	}

	mkdir := &cobra.Command{
		Use: "mkdir PATH", Short: "Create a directory", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			root, name := "/", args[0]
			if i := strings.LastIndex(args[0], "/"); i > 0 {
				root, name = args[0][:i], args[0][i+1:]
			}
			if err := c.CreateFolder(cmd.Context(), id, root, name); err != nil {
				return err
			}
			return o.print(cmd, map[string]string{"created": args[0]})
		},
	}

	download := &cobra.Command{
		Use: "download PATH", Aliases: []string{"url"}, Short: "Get a signed download URL for a file", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			u, err := c.DownloadURL(cmd.Context(), id, args[0])
			if err != nil {
				return err
			}
			return o.emit(cmd, map[string]string{"url": u}, func(w io.Writer) { fmt.Fprintln(w, u) })
		},
	}

	compress := &cobra.Command{
		Use: "compress PATH...", Aliases: []string{"archive"}, Short: "Create a tar.gz from the given paths", Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			root, files := splitRoot(args)
			f, err := c.Compress(cmd.Context(), id, root, files)
			if err != nil {
				return err
			}
			return o.print(cmd, f)
		},
	}

	decompress := &cobra.Command{
		Use: "decompress ARCHIVE", Aliases: []string{"extract"}, Short: "Extract an archive in place", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			root, files := splitRoot(args)
			if err := c.Decompress(cmd.Context(), id, root, files[0]); err != nil {
				return err
			}
			return o.print(cmd, map[string]string{"extracted": args[0]})
		},
	}

	root.AddCommand(ls, cat, write, rm, mv, cp, mkdir, download, compress, decompress)
	return root
}

// splitRoot separates a common parent directory from the file names, which is
// the shape the panel's file endpoints expect.
func splitRoot(paths []string) (string, []string) {
	root := "/"
	if i := strings.LastIndex(paths[0], "/"); i > 0 {
		root = paths[0][:i]
	}
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		if i := strings.LastIndex(p, "/"); i >= 0 {
			names = append(names, p[i+1:])
		} else {
			names = append(names, p)
		}
	}
	return root, names
}

// --- backups ----------------------------------------------------------------

func backupCommand(o *options) *cobra.Command {
	root := &cobra.Command{Use: "backup", Aliases: []string{"backups", "b"}, Short: "Create, restore and manage backups"}

	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List backups", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			bs, err := c.Backups(cmd.Context(), id)
			if err != nil {
				return err
			}
			return o.emit(cmd, bs, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "UUID\tNAME\tSIZE\tLOCKED\tOK\tCREATED")
				for _, b := range bs {
					fmt.Fprintf(t, "%s\t%s\t%s\t%t\t%t\t%s\n",
						b.UUID, b.Name, humanBytes(b.Bytes), b.IsLocked, b.IsSuccessful, b.CreatedAt)
				}
				t.Flush()
			})
		},
	}

	var name, ignored string
	var locked bool
	create := &cobra.Command{
		Use: "create", Aliases: []string{"new"}, Short: "Start a new backup", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			b, err := c.CreateBackup(cmd.Context(), id, name, ignored, locked)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "Backup started; it completes in the background.\n")
			return o.print(cmd, b)
		},
	}
	create.Flags().StringVar(&name, "name", "", "Backup name (panel generates one if empty)")
	create.Flags().StringVar(&ignored, "ignore", "", "Newline-separated ignore patterns")
	create.Flags().BoolVar(&locked, "locked", false, "Protect the backup from deletion")

	download := &cobra.Command{
		Use: "download UUID", Short: "Get a signed download URL for a backup", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			u, err := c.BackupDownloadURL(cmd.Context(), id, args[0])
			if err != nil {
				return err
			}
			return o.emit(cmd, map[string]string{"url": u}, func(w io.Writer) { fmt.Fprintln(w, u) })
		},
	}

	var truncate bool
	restore := &cobra.Command{
		Use: "restore UUID", Short: "Restore a backup over the server's files", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			warn := fmt.Sprintf("Restore backup %s onto %s?", args[0], id)
			if truncate {
				warn += " --truncate DELETES every existing file first."
			}
			if err := o.confirm(cmd, warn); err != nil {
				return err
			}
			if err := c.RestoreBackup(cmd.Context(), id, args[0], truncate); err != nil {
				return err
			}
			return o.print(cmd, map[string]any{"restore": "started", "backup": args[0], "truncate": truncate})
		},
	}
	restore.Flags().BoolVar(&truncate, "truncate", false, "Delete all existing files before restoring")

	del := &cobra.Command{
		Use: "delete UUID", Aliases: []string{"rm"}, Short: "Delete a backup", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			if err := o.confirm(cmd, fmt.Sprintf("Delete backup %s from %s? This cannot be undone.", args[0], id)); err != nil {
				return err
			}
			if err := c.DeleteBackup(cmd.Context(), id, args[0]); err != nil {
				return err
			}
			return o.print(cmd, map[string]string{"deleted": args[0]})
		},
	}

	lock := &cobra.Command{
		Use: "lock UUID", Short: "Toggle deletion protection on a backup", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			b, err := c.ToggleBackupLock(cmd.Context(), id, args[0])
			if err != nil {
				return err
			}
			return o.print(cmd, b)
		},
	}

	root.AddCommand(list, create, download, restore, del, lock)
	return root
}

// --- databases --------------------------------------------------------------

func dbCommand(o *options) *cobra.Command {
	root := &cobra.Command{Use: "db", Aliases: []string{"database", "databases"}, Short: "Manage server databases"}

	var withPassword bool
	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List databases", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			dbs, err := c.Databases(cmd.Context(), id, withPassword)
			if err != nil {
				return err
			}
			return o.emit(cmd, dbs, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "ID\tNAME\tUSERNAME\tHOST\tFROM")
				for _, d := range dbs {
					fmt.Fprintf(t, "%s\t%s\t%s\t%s:%d\t%s\n",
						d.ID, d.Name, d.Username, d.Host.Address, d.Host.Port, d.ConnectionsFrom)
				}
				t.Flush()
			})
		},
	}
	list.Flags().BoolVar(&withPassword, "show-password", false, "Include the database password in the output")

	var remote string
	create := &cobra.Command{
		Use: "create NAME", Short: "Create a database", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			d, err := c.CreateDatabase(cmd.Context(), id, args[0], remote)
			if err != nil {
				return err
			}
			return o.print(cmd, d)
		},
	}
	create.Flags().StringVar(&remote, "remote", "%", "Hosts allowed to connect")

	rotate := &cobra.Command{
		Use: "rotate ID", Short: "Generate a new password for a database", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			d, err := c.RotateDatabasePassword(cmd.Context(), id, args[0])
			if err != nil {
				return err
			}
			return o.print(cmd, d)
		},
	}

	del := &cobra.Command{
		Use: "delete ID", Aliases: []string{"rm"}, Short: "Delete a database", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			if err := o.confirm(cmd, fmt.Sprintf("Delete database %s from %s? All its data is lost.", args[0], id)); err != nil {
				return err
			}
			if err := c.DeleteDatabase(cmd.Context(), id, args[0]); err != nil {
				return err
			}
			return o.print(cmd, map[string]string{"deleted": args[0]})
		},
	}

	root.AddCommand(list, create, rotate, del)
	return root
}

// --- schedules --------------------------------------------------------------

func scheduleCommand(o *options) *cobra.Command {
	root := &cobra.Command{Use: "schedule", Aliases: []string{"schedules", "cron"}, Short: "Manage scheduled tasks"}

	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List schedules", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			ss, err := c.Schedules(cmd.Context(), id)
			if err != nil {
				return err
			}
			return o.emit(cmd, ss, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "ID\tNAME\tCRON\tACTIVE\tNEXT RUN")
				for _, s := range ss {
					cron := fmt.Sprintf("%s %s %s %s %s",
						s.Cron.Minute, s.Cron.Hour, s.Cron.DayOfMonth, s.Cron.Month, s.Cron.DayOfWeek)
					fmt.Fprintf(t, "%d\t%s\t%s\t%t\t%s\n", s.ID, s.Name, cron, s.IsActive, s.NextRunAt)
				}
				t.Flush()
			})
		},
	}

	spec := ptero.ScheduleSpec{Active: true}
	create := &cobra.Command{
		Use: "create NAME", Short: "Create a schedule", Args: cobra.ExactArgs(1),
		Example: "  pterocli schedule create nightly-backup --hour 4 --minute 0",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			spec.Name = args[0]
			s, err := c.CreateSchedule(cmd.Context(), id, spec)
			if err != nil {
				return err
			}
			return o.print(cmd, s)
		},
	}
	create.Flags().StringVar(&spec.Minute, "minute", "*", "Cron minute field")
	create.Flags().StringVar(&spec.Hour, "hour", "*", "Cron hour field")
	create.Flags().StringVar(&spec.DayOfMonth, "day-of-month", "*", "Cron day-of-month field")
	create.Flags().StringVar(&spec.Month, "month", "*", "Cron month field")
	create.Flags().StringVar(&spec.DayOfWeek, "day-of-week", "*", "Cron day-of-week field")
	create.Flags().BoolVar(&spec.Active, "active", true, "Enable the schedule")
	create.Flags().BoolVar(&spec.OnlyWhenOnline, "only-when-online", false, "Skip the run when the server is offline")

	run := &cobra.Command{
		Use: "run ID", Aliases: []string{"execute", "trigger"}, Short: "Run a schedule now", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			n, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("schedule ID must be a number, got %q", args[0])
			}
			if err := c.RunSchedule(cmd.Context(), id, n); err != nil {
				return err
			}
			return o.print(cmd, map[string]any{"schedule": n, "triggered": true})
		},
	}

	del := &cobra.Command{
		Use: "delete ID", Aliases: []string{"rm"}, Short: "Delete a schedule", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			n, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("schedule ID must be a number, got %q", args[0])
			}
			if err := o.confirm(cmd, fmt.Sprintf("Delete schedule %d from %s?", n, id)); err != nil {
				return err
			}
			if err := c.DeleteSchedule(cmd.Context(), id, n); err != nil {
				return err
			}
			return o.print(cmd, map[string]any{"deleted": n})
		},
	}

	var offset int
	var continueOnFailure bool
	task := &cobra.Command{
		Use: "task SCHEDULE_ID ACTION PAYLOAD", Short: "Add a task to a schedule (action: command, power, backup)",
		Args: cobra.ExactArgs(3),
		Example: "  pterocli schedule task 3 command \"say restarting soon\"\n" +
			"  pterocli schedule task 3 power restart --offset 60",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			n, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("schedule ID must be a number, got %q", args[0])
			}
			t, err := c.CreateTask(cmd.Context(), id, n, args[1], args[2], offset, continueOnFailure)
			if err != nil {
				return err
			}
			return o.print(cmd, t)
		},
	}
	task.Flags().IntVar(&offset, "offset", 0, "Seconds to wait after the previous task")
	task.Flags().BoolVar(&continueOnFailure, "continue-on-failure", false, "Keep going if this task fails")

	root.AddCommand(list, create, run, del, task)
	return root
}

// --- network ----------------------------------------------------------------

func netCommand(o *options) *cobra.Command {
	root := &cobra.Command{Use: "net", Aliases: []string{"network", "allocations"}, Short: "Manage network allocations"}

	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List allocations", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			as, err := c.Allocations(cmd.Context(), id)
			if err != nil {
				return err
			}
			return o.emit(cmd, as, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "ID\tADDRESS\tPRIMARY\tNOTES")
				for _, a := range as {
					addr := fmt.Sprintf("%s:%d", a.IP, a.Port)
					if a.IPAlias != "" {
						addr = fmt.Sprintf("%s:%d (%s)", a.IP, a.Port, a.IPAlias)
					}
					fmt.Fprintf(t, "%d\t%s\t%t\t%s\n", a.ID, addr, a.IsDefault, a.Notes)
				}
				t.Flush()
			})
		},
	}

	add := &cobra.Command{
		Use: "add", Short: "Assign a new allocation from the node", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			a, err := c.AssignAllocation(cmd.Context(), id)
			if err != nil {
				return err
			}
			return o.print(cmd, a)
		},
	}

	primary := &cobra.Command{
		Use: "primary ID", Short: "Make an allocation primary", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			n, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("allocation ID must be a number, got %q", args[0])
			}
			a, err := c.SetPrimaryAllocation(cmd.Context(), id, n)
			if err != nil {
				return err
			}
			return o.print(cmd, a)
		},
	}

	note := &cobra.Command{
		Use: "note ID TEXT", Short: "Set an allocation's note", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			n, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("allocation ID must be a number, got %q", args[0])
			}
			a, err := c.SetAllocationNote(cmd.Context(), id, n, args[1])
			if err != nil {
				return err
			}
			return o.print(cmd, a)
		},
	}

	del := &cobra.Command{
		Use: "delete ID", Aliases: []string{"rm"}, Short: "Release an allocation", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			n, err := strconv.Atoi(args[0])
			if err != nil {
				return fmt.Errorf("allocation ID must be a number, got %q", args[0])
			}
			if err := c.DeleteAllocation(cmd.Context(), id, n); err != nil {
				return err
			}
			return o.print(cmd, map[string]any{"released": n})
		},
	}

	root.AddCommand(list, add, primary, note, del)
	return root
}

// --- startup ----------------------------------------------------------------

func startupCommand(o *options) *cobra.Command {
	root := &cobra.Command{Use: "startup", Aliases: []string{"vars", "env"}, Short: "View and change startup variables"}

	var showSecrets bool
	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "Show startup variables and the resolved command",
		Long: "Show startup variables and the resolved startup command.\n\n" +
			"Values of variables whose name suggests a credential (PASSWORD, TOKEN, RCON,\n" +
			"SECRET and similar) are redacted by default, because these listings get pasted\n" +
			"into issues and chat logs. Pass --show-secrets to print them. The startup\n" +
			"command is filtered the same way, since it interpolates the same values.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			vars, command, err := c.Startup(cmd.Context(), id)
			if err != nil {
				return err
			}

			shown := make([]ptero.Variable, len(vars))
			copy(shown, vars)
			redacted := 0
			if !showSecrets {
				for i := range shown {
					if ptero.IsSecret(shown[i].EnvVariable) && shown[i].ServerValue != "" {
						command = strings.ReplaceAll(command, shown[i].ServerValue, "<redacted>")
						shown[i].ServerValue = ptero.Redact(shown[i].ServerValue)
						redacted++
					}
				}
			}

			return o.emit(cmd, map[string]any{"variables": shown, "startup_command": command}, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "VARIABLE\tVALUE\tEDITABLE")
				for _, v := range shown {
					fmt.Fprintf(t, "%s\t%s\t%t\n", v.EnvVariable, v.ServerValue, v.IsEditable)
				}
				t.Flush()
				fmt.Fprintf(w, "\nStartup command:\n  %s\n", command)
				if redacted > 0 {
					fmt.Fprintf(w, "\n%d value(s) redacted; pass --show-secrets to reveal.\n", redacted)
				}
			})
		},
	}
	list.Flags().BoolVar(&showSecrets, "show-secrets", false, "Print credential-like values instead of redacting them")

	set := &cobra.Command{
		Use: "set KEY VALUE", Short: "Set a startup variable", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			v, err := c.SetVariable(cmd.Context(), id, args[0], args[1])
			if err != nil {
				return err
			}
			return o.print(cmd, v)
		},
	}

	root.AddCommand(list, set)
	return root
}

// --- subusers ---------------------------------------------------------------

func subuserCommand(o *options) *cobra.Command {
	root := &cobra.Command{Use: "subuser", Aliases: []string{"subusers", "share"}, Short: "Manage who else can access this server"}

	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List subusers", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			us, err := c.Subusers(cmd.Context(), id)
			if err != nil {
				return err
			}
			return o.emit(cmd, us, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "UUID\tUSERNAME\tEMAIL\t2FA\tPERMISSIONS")
				for _, u := range us {
					fmt.Fprintf(t, "%s\t%s\t%s\t%t\t%d\n", u.UUID, u.Username, u.Email, u.TwoFactor, len(u.Permissions))
				}
				t.Flush()
			})
		},
	}

	var perms []string
	add := &cobra.Command{
		Use: "add EMAIL", Short: "Invite a subuser", Args: cobra.ExactArgs(1),
		Example: "  pterocli subuser add someone@example.com --permission control.console --permission control.start",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			if len(perms) == 0 {
				return fmt.Errorf("specify at least one --permission; see 'pterocli account permissions' for the list")
			}
			u, err := c.CreateSubuser(cmd.Context(), id, args[0], perms)
			if err != nil {
				return err
			}
			return o.print(cmd, u)
		},
	}
	add.Flags().StringArrayVar(&perms, "permission", nil, "Permission to grant; repeat for multiple")

	del := &cobra.Command{
		Use: "remove UUID", Aliases: []string{"rm"}, Short: "Remove a subuser", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, id, err := o.withServer(cmd, nil)
			if err != nil {
				return err
			}
			if err := c.DeleteSubuser(cmd.Context(), id, args[0]); err != nil {
				return err
			}
			return o.print(cmd, map[string]string{"removed": args[0]})
		},
	}

	root.AddCommand(list, add, del)
	return root
}

// --- account ----------------------------------------------------------------

func accountCommand(o *options) *cobra.Command {
	root := &cobra.Command{Use: "account", Aliases: []string{"me"}, Short: "Inspect the authenticated account"}

	info := &cobra.Command{
		Use: "info", Short: "Show account details", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := o.client()
			if err != nil {
				return err
			}
			a, err := c.Account(cmd.Context())
			if err != nil {
				return err
			}
			return o.emit(cmd, a, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintf(t, "Username\t%s\n", a.Username)
				fmt.Fprintf(t, "Email\t%s\n", a.Email)
				fmt.Fprintf(t, "Name\t%s %s\n", a.FirstName, a.LastName)
				fmt.Fprintf(t, "Administrator\t%t\n", a.Admin)
				t.Flush()
			})
		},
	}

	keys := &cobra.Command{
		Use: "keys", Short: "List this account's API keys (never their secrets)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := o.client()
			if err != nil {
				return err
			}
			ks, err := c.APIKeys(cmd.Context())
			if err != nil {
				return err
			}
			return o.emit(cmd, ks, func(w io.Writer) {
				t := tw(w)
				fmt.Fprintln(t, "IDENTIFIER\tDESCRIPTION\tLAST USED\tCREATED")
				for _, k := range ks {
					fmt.Fprintf(t, "%s\t%s\t%s\t%s\n", k.Identifier, k.Description, k.LastUsedAt, k.CreatedAt)
				}
				t.Flush()
			})
		},
	}

	perms := &cobra.Command{
		Use: "permissions", Short: "List every permission the panel defines", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := o.client()
			if err != nil {
				return err
			}
			p, err := c.Permissions(cmd.Context())
			if err != nil {
				return err
			}
			return o.print(cmd, p)
		},
	}

	root.AddCommand(info, keys, perms)
	return root
}
