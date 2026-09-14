package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"pterocli.local/ptero/internal/config"
	"pterocli.local/ptero/internal/httpx"
	"pterocli.local/ptero/internal/ptero"
)

var Version = "0.1.0-dev"

type options struct {
	configPath, profile, format, server string
	timeout                             time.Duration
	allowHTTP                           bool
	yes                                 bool
}

func New(in io.Reader, out, errOut io.Writer) *cobra.Command {
	o := &options{}
	r := &cobra.Command{
		Use:     "pterocli",
		Short:   "Manage Pterodactyl panel servers from the command line",
		Version: Version,
		Long: "Manage Pterodactyl panel servers from the command line.\n\n" +
			"Reads a Client API key for everyday work and, where an operation is\n" +
			"administrator-only, a separate Application key. Neither is ever written\n" +
			"to disk by this tool.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	r.SetIn(in)
	r.SetOut(out)
	r.SetErr(errOut)

	f := r.PersistentFlags()
	f.StringVar(&o.configPath, "config", "", "Configuration JSON path")
	f.StringVar(&o.profile, "profile", "", "Named configuration profile")
	f.StringVarP(&o.format, "output", "o", "table", "Output: table, json, compact, raw")
	f.StringVarP(&o.server, "server", "s", "", "Server identifier; defaults to the configured server")
	f.DurationVar(&o.timeout, "timeout", 30*time.Second, "Timeout per HTTP attempt")
	f.BoolVar(&o.allowHTTP, "allow-http", false, "Allow plaintext HTTP outside loopback on a trusted network")
	f.BoolVar(&o.yes, "yes", false, "Do not prompt before destructive operations")

	r.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if o.timeout <= 0 {
			return errors.New("--timeout must be positive")
		}
		switch o.format {
		case "table", "json", "compact", "raw":
			return nil
		}
		return errors.New("--output must be table, json, compact, or raw")
	}

	r.AddCommand(
		serverCommands(o)...,
	)
	r.AddCommand(
		filesCommand(o), backupCommand(o), dbCommand(o), scheduleCommand(o),
		netCommand(o), startupCommand(o), subuserCommand(o), accountCommand(o),
		adminCommand(o), apiCommand(o), configCommand(o), doctorCommand(o),
	)
	return r
}

func (o *options) settings() (config.Settings, error) {
	s, e := config.Load(o.configPath, o.profile)
	if e == nil && s.AllowHTTP {
		o.allowHTTP = true
	}
	return s, e
}

func (o *options) client() (*ptero.Client, config.Settings, error) {
	s, err := o.settings()
	if err != nil {
		return nil, s, err
	}
	ct, err := s.ClientToken()
	if err != nil {
		return nil, s, err
	}
	at, err := s.AppToken()
	if err != nil {
		return nil, s, err
	}
	h := httpx.New(o.timeout, false, o.allowHTTP)
	// The panel authenticates with a header, so its error bodies carry
	// diagnostics rather than credentials and are safe to surface.
	h.CaptureErrorBody = true
	return ptero.New(ptero.Options{
		HTTP:        h,
		BaseURL:     s.URL,
		ClientToken: ct,
		AppToken:    at,
	}), s, nil
}

// target resolves which server a command acts on: an explicit --server, then
// the configured default, then the only server the key can see.
func (o *options) target(cmd *cobra.Command, c *ptero.Client, s config.Settings, args []string) (string, error) {
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		return args[0], nil
	}
	if o.server != "" {
		return o.server, nil
	}
	if s.DefaultServer != "" {
		return s.DefaultServer, nil
	}
	servers, err := c.Servers(cmd.Context())
	if err != nil {
		return "", err
	}
	switch len(servers) {
	case 0:
		return "", errors.New("this API key can see no servers")
	case 1:
		return servers[0].Identifier, nil
	}
	names := make([]string, 0, len(servers))
	for _, sv := range servers {
		names = append(names, fmt.Sprintf("  %s  %s", sv.Identifier, sv.Name))
	}
	return "", fmt.Errorf("several servers are available; pass --server or set default_server:\n%s",
		strings.Join(names, "\n"))
}

// confirm gates a destructive action unless --yes was given.
func (o *options) confirm(cmd *cobra.Command, what string) error {
	if o.yes {
		return nil
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "%s\nType 'yes' to continue: ", what)
	var answer string
	fmt.Fscanln(cmd.InOrStdin(), &answer)
	if strings.TrimSpace(strings.ToLower(answer)) != "yes" {
		return errors.New("aborted")
	}
	return nil
}

func (o *options) print(cmd *cobra.Command, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return o.printBytes(cmd, b)
}

func (o *options) printBytes(cmd *cobra.Command, b []byte) error {
	if o.format != "raw" && len(bytes.TrimSpace(b)) > 0 {
		var dst bytes.Buffer
		var e error
		if o.format == "compact" {
			e = json.Compact(&dst, b)
		} else {
			e = json.Indent(&dst, b, "", "  ")
		}
		if e != nil {
			return errors.New("response is not JSON; use --output raw")
		}
		b = dst.Bytes()
	}
	if len(b) == 0 {
		return nil
	}
	if _, e := cmd.OutOrStdout().Write(b); e != nil {
		return e
	}
	if b[len(b)-1] != '\n' {
		_, e := fmt.Fprintln(cmd.OutOrStdout())
		return e
	}
	return nil
}

// emit renders a table when the caller asked for one and there is a renderer,
// and falls back to JSON otherwise.
func (o *options) emit(cmd *cobra.Command, v any, table func(io.Writer)) error {
	if o.format == "table" && table != nil {
		table(cmd.OutOrStdout())
		return nil
	}
	if o.format == "table" {
		o.format = "json"
		defer func() { o.format = "table" }()
	}
	return o.print(cmd, v)
}

func bodyInput(cmd *cobra.Command, s string) ([]byte, error) {
	if s == "" {
		return nil, nil
	}
	if s == "-" {
		return readBounded(cmd.InOrStdin())
	}
	if s[0] == '@' {
		f, e := os.Open(s[1:])
		if e != nil {
			return nil, e
		}
		defer f.Close()
		return readBounded(f)
	}
	return []byte(s), nil
}

func readBounded(r io.Reader) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, 32<<20+1))
	if e != nil {
		return nil, e
	}
	if len(b) > 32<<20 {
		return nil, errors.New("input exceeds 32 MiB")
	}
	return b, nil
}

func humanBytes(n int64) string {
	const u = 1024
	if n < u {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(u), 0
	for v := n / u; v >= u; v /= u {
		div *= u
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
