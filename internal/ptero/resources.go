package ptero

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// --- files ------------------------------------------------------------------

type FileObject struct {
	Name       string `json:"name"`
	Mode       string `json:"mode"`
	ModeBits   string `json:"mode_bits"`
	Size       int64  `json:"size"`
	IsFile     bool   `json:"is_file"`
	IsSymlink  bool   `json:"is_symlink"`
	MimeType   string `json:"mimetype"`
	CreatedAt  string `json:"created_at"`
	ModifiedAt string `json:"modified_at"`
}

func (c *Client) ListFiles(ctx context.Context, id, dir string) ([]FileObject, error) {
	var l list[FileObject]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/files/list", id),
		url.Values{"directory": {dir}}, nil, &l)
	return collect(l), err
}

func (c *Client) ReadFile(ctx context.Context, id, path string) ([]byte, error) {
	return c.Do(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/files/contents", id),
		url.Values{"file": {path}}, nil)
}

func (c *Client) WriteFile(ctx context.Context, id, path string, content []byte) error {
	_, err := c.Do(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/files/write", id),
		url.Values{"file": {path}}, content)
	return err
}

// DownloadURL returns a signed, time-limited URL for retrieving a file.
func (c *Client) DownloadURL(ctx context.Context, id, path string) (string, error) {
	var i item[struct {
		URL string `json:"url"`
	}]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/files/download", id),
		url.Values{"file": {path}}, nil, &i)
	return i.Attributes.URL, err
}

// UploadURL returns a signed URL that accepts a multipart upload.
func (c *Client) UploadURL(ctx context.Context, id string) (string, error) {
	var i item[struct {
		URL string `json:"url"`
	}]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/files/upload", id), nil, nil, &i)
	return i.Attributes.URL, err
}

func (c *Client) DeleteFiles(ctx context.Context, id, root string, files []string) error {
	_, err := c.Do(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/files/delete", id), nil,
		map[string]any{"root": root, "files": files})
	return err
}

type RenamePair struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func (c *Client) RenameFiles(ctx context.Context, id, root string, pairs []RenamePair) error {
	_, err := c.Do(ctx, ClientAPI, "PUT", Path(ClientAPI, "/servers/%s/files/rename", id), nil,
		map[string]any{"root": root, "files": pairs})
	return err
}

func (c *Client) CopyFile(ctx context.Context, id, location string) error {
	_, err := c.Do(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/files/copy", id), nil,
		map[string]string{"location": location})
	return err
}

func (c *Client) CreateFolder(ctx context.Context, id, root, name string) error {
	_, err := c.Do(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/files/create-folder", id), nil,
		map[string]string{"root": root, "name": name})
	return err
}

// Compress archives files into a new tar.gz inside root.
func (c *Client) Compress(ctx context.Context, id, root string, files []string) (FileObject, error) {
	var i item[FileObject]
	err := c.JSON(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/files/compress", id), nil,
		map[string]any{"root": root, "files": files}, &i)
	return i.Attributes, err
}

func (c *Client) Decompress(ctx context.Context, id, root, file string) error {
	_, err := c.Do(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/files/decompress", id), nil,
		map[string]string{"root": root, "file": file})
	return err
}

// --- backups ----------------------------------------------------------------

type Backup struct {
	UUID         string   `json:"uuid"`
	Name         string   `json:"name"`
	IgnoredFiles []string `json:"ignored_files"`
	Checksum     string   `json:"checksum"`
	Bytes        int64    `json:"bytes"`
	IsSuccessful bool     `json:"is_successful"`
	IsLocked     bool     `json:"is_locked"`
	CreatedAt    string   `json:"created_at"`
	CompletedAt  string   `json:"completed_at"`
}

func (c *Client) Backups(ctx context.Context, id string) ([]Backup, error) {
	var l list[Backup]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/backups", id), nil, nil, &l)
	return collect(l), err
}

func (c *Client) CreateBackup(ctx context.Context, id, name, ignored string, locked bool) (Backup, error) {
	body := map[string]any{"is_locked": locked}
	if name != "" {
		body["name"] = name
	}
	if ignored != "" {
		body["ignored"] = ignored
	}
	var i item[Backup]
	err := c.JSON(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/backups", id), nil, body, &i)
	return i.Attributes, err
}

func (c *Client) Backup(ctx context.Context, id, backup string) (Backup, error) {
	var i item[Backup]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/backups/%s", id, backup), nil, nil, &i)
	return i.Attributes, err
}

func (c *Client) BackupDownloadURL(ctx context.Context, id, backup string) (string, error) {
	var i item[struct {
		URL string `json:"url"`
	}]
	err := c.JSON(ctx, ClientAPI, "GET",
		Path(ClientAPI, "/servers/%s/backups/%s/download", id, backup), nil, nil, &i)
	return i.Attributes.URL, err
}

// RestoreBackup replaces the server's files. truncate wipes the directory first.
func (c *Client) RestoreBackup(ctx context.Context, id, backup string, truncate bool) error {
	_, err := c.Do(ctx, ClientAPI, "POST",
		Path(ClientAPI, "/servers/%s/backups/%s/restore", id, backup), nil,
		map[string]bool{"truncate": truncate})
	return err
}

func (c *Client) DeleteBackup(ctx context.Context, id, backup string) error {
	_, err := c.Do(ctx, ClientAPI, "DELETE", Path(ClientAPI, "/servers/%s/backups/%s", id, backup), nil, nil)
	return err
}

// ToggleBackupLock locks or unlocks a backup against deletion.
func (c *Client) ToggleBackupLock(ctx context.Context, id, backup string) (Backup, error) {
	var i item[Backup]
	err := c.JSON(ctx, ClientAPI, "POST",
		Path(ClientAPI, "/servers/%s/backups/%s/lock", id, backup), nil, nil, &i)
	return i.Attributes, err
}

// --- databases --------------------------------------------------------------

type Database struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Username        string `json:"username"`
	ConnectionsFrom string `json:"connections_from"`
	MaxConnections  int    `json:"max_connections"`
	Host            struct {
		Address string `json:"address"`
		Port    int    `json:"port"`
	} `json:"host"`
	Relationships struct {
		Password struct {
			Attributes struct {
				Password string `json:"password"`
			} `json:"attributes"`
		} `json:"password"`
	} `json:"relationships"`
}

func (c *Client) Databases(ctx context.Context, id string, includePassword bool) ([]Database, error) {
	q := url.Values{}
	if includePassword {
		q.Set("include", "password")
	}
	var l list[Database]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/databases", id), q, nil, &l)
	return collect(l), err
}

func (c *Client) CreateDatabase(ctx context.Context, id, name, remote string) (Database, error) {
	if remote == "" {
		remote = "%"
	}
	var i item[Database]
	err := c.JSON(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/databases", id), nil,
		map[string]string{"database": name, "remote": remote}, &i)
	return i.Attributes, err
}

func (c *Client) RotateDatabasePassword(ctx context.Context, id, db string) (Database, error) {
	var i item[Database]
	err := c.JSON(ctx, ClientAPI, "POST",
		Path(ClientAPI, "/servers/%s/databases/%s/rotate-password", id, db), nil, nil, &i)
	return i.Attributes, err
}

func (c *Client) DeleteDatabase(ctx context.Context, id, db string) error {
	_, err := c.Do(ctx, ClientAPI, "DELETE", Path(ClientAPI, "/servers/%s/databases/%s", id, db), nil, nil)
	return err
}

// --- schedules --------------------------------------------------------------

type Schedule struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Cron struct {
		DayOfWeek  string `json:"day_of_week"`
		DayOfMonth string `json:"day_of_month"`
		Month      string `json:"month"`
		Hour       string `json:"hour"`
		Minute     string `json:"minute"`
	} `json:"cron"`
	IsActive       bool   `json:"is_active"`
	IsProcessing   bool   `json:"is_processing"`
	OnlyWhenOnline bool   `json:"only_when_online"`
	LastRunAt      string `json:"last_run_at"`
	NextRunAt      string `json:"next_run_at"`
	Relationships  struct {
		Tasks list[Task] `json:"tasks"`
	} `json:"relationships"`
}

type Task struct {
	ID                int    `json:"id"`
	SequenceID        int    `json:"sequence_id"`
	Action            string `json:"action"`
	Payload           string `json:"payload"`
	TimeOffset        int    `json:"time_offset"`
	IsQueued          bool   `json:"is_queued"`
	ContinueOnFailure bool   `json:"continue_on_failure"`
}

func (c *Client) Schedules(ctx context.Context, id string) ([]Schedule, error) {
	var l list[Schedule]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/schedules", id), nil, nil, &l)
	return collect(l), err
}

type ScheduleSpec struct {
	Name           string
	Minute, Hour   string
	DayOfMonth     string
	Month          string
	DayOfWeek      string
	Active         bool
	OnlyWhenOnline bool
}

func (s ScheduleSpec) body() map[string]any {
	def := func(v, d string) string {
		if v == "" {
			return d
		}
		return v
	}
	return map[string]any{
		"name":             s.Name,
		"minute":           def(s.Minute, "*"),
		"hour":             def(s.Hour, "*"),
		"day_of_month":     def(s.DayOfMonth, "*"),
		"month":            def(s.Month, "*"),
		"day_of_week":      def(s.DayOfWeek, "*"),
		"is_active":        s.Active,
		"only_when_online": s.OnlyWhenOnline,
	}
}

func (c *Client) CreateSchedule(ctx context.Context, id string, s ScheduleSpec) (Schedule, error) {
	var i item[Schedule]
	err := c.JSON(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/schedules", id), nil, s.body(), &i)
	return i.Attributes, err
}

func (c *Client) UpdateSchedule(ctx context.Context, id string, schedule int, s ScheduleSpec) (Schedule, error) {
	var i item[Schedule]
	err := c.JSON(ctx, ClientAPI, "POST",
		Path(ClientAPI, "/servers/%s/schedules/%s", id, strconv.Itoa(schedule)), nil, s.body(), &i)
	return i.Attributes, err
}

func (c *Client) DeleteSchedule(ctx context.Context, id string, schedule int) error {
	_, err := c.Do(ctx, ClientAPI, "DELETE",
		Path(ClientAPI, "/servers/%s/schedules/%s", id, strconv.Itoa(schedule)), nil, nil)
	return err
}

func (c *Client) RunSchedule(ctx context.Context, id string, schedule int) error {
	_, err := c.Do(ctx, ClientAPI, "POST",
		Path(ClientAPI, "/servers/%s/schedules/%s/execute", id, strconv.Itoa(schedule)), nil, nil)
	return err
}

// CreateTask adds a step to a schedule. action is command, power or backup.
func (c *Client) CreateTask(ctx context.Context, id string, schedule int, action, payload string, offset int, continueOnFailure bool) (Task, error) {
	switch action {
	case "command", "power", "backup":
	default:
		return Task{}, fmt.Errorf("task action must be command, power or backup, got %q", action)
	}
	var i item[Task]
	err := c.JSON(ctx, ClientAPI, "POST",
		Path(ClientAPI, "/servers/%s/schedules/%s/tasks", id, strconv.Itoa(schedule)), nil,
		map[string]any{
			"action": action, "payload": payload,
			"time_offset": offset, "continue_on_failure": continueOnFailure,
		}, &i)
	return i.Attributes, err
}

func (c *Client) DeleteTask(ctx context.Context, id string, schedule, task int) error {
	_, err := c.Do(ctx, ClientAPI, "DELETE",
		Path(ClientAPI, "/servers/%s/schedules/%s/tasks/%s", id,
			strconv.Itoa(schedule), strconv.Itoa(task)), nil, nil)
	return err
}

// --- network ----------------------------------------------------------------

type Allocation struct {
	ID        int    `json:"id"`
	IP        string `json:"ip"`
	IPAlias   string `json:"ip_alias"`
	Port      int    `json:"port"`
	Notes     string `json:"notes"`
	IsDefault bool   `json:"is_default"`
}

func (c *Client) Allocations(ctx context.Context, id string) ([]Allocation, error) {
	var l list[Allocation]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/network/allocations", id), nil, nil, &l)
	return collect(l), err
}

func (c *Client) AssignAllocation(ctx context.Context, id string) (Allocation, error) {
	var i item[Allocation]
	err := c.JSON(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/network/allocations", id), nil, nil, &i)
	return i.Attributes, err
}

func (c *Client) SetPrimaryAllocation(ctx context.Context, id string, alloc int) (Allocation, error) {
	var i item[Allocation]
	err := c.JSON(ctx, ClientAPI, "POST",
		Path(ClientAPI, "/servers/%s/network/allocations/%s/primary", id, strconv.Itoa(alloc)), nil, nil, &i)
	return i.Attributes, err
}

func (c *Client) SetAllocationNote(ctx context.Context, id string, alloc int, note string) (Allocation, error) {
	var i item[Allocation]
	err := c.JSON(ctx, ClientAPI, "POST",
		Path(ClientAPI, "/servers/%s/network/allocations/%s", id, strconv.Itoa(alloc)), nil,
		map[string]string{"notes": note}, &i)
	return i.Attributes, err
}

func (c *Client) DeleteAllocation(ctx context.Context, id string, alloc int) error {
	_, err := c.Do(ctx, ClientAPI, "DELETE",
		Path(ClientAPI, "/servers/%s/network/allocations/%s", id, strconv.Itoa(alloc)), nil, nil)
	return err
}

// --- startup ----------------------------------------------------------------

type Variable struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	EnvVariable  string `json:"env_variable"`
	DefaultValue string `json:"default_value"`
	ServerValue  string `json:"server_value"`
	IsEditable   bool   `json:"is_editable"`
	Rules        string `json:"rules"`
}

func (c *Client) Startup(ctx context.Context, id string) ([]Variable, string, error) {
	var l struct {
		list[Variable]
		Meta struct {
			StartupCommand    string `json:"startup_command"`
			RawStartupCommand string `json:"raw_startup_command"`
		} `json:"meta"`
	}
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/startup", id), nil, nil, &l)
	return collect(l.list), l.Meta.StartupCommand, err
}

func (c *Client) SetVariable(ctx context.Context, id, key, value string) (Variable, error) {
	var i item[Variable]
	err := c.JSON(ctx, ClientAPI, "PUT", Path(ClientAPI, "/servers/%s/startup/variable", id), nil,
		map[string]string{"key": key, "value": value}, &i)
	return i.Attributes, err
}

// --- subusers ---------------------------------------------------------------

type Subuser struct {
	UUID        string   `json:"uuid"`
	Username    string   `json:"username"`
	Email       string   `json:"email"`
	Image       string   `json:"image"`
	TwoFactor   bool     `json:"2fa_enabled"`
	CreatedAt   string   `json:"created_at"`
	Permissions []string `json:"permissions"`
}

func (c *Client) Subusers(ctx context.Context, id string) ([]Subuser, error) {
	var l list[Subuser]
	err := c.JSON(ctx, ClientAPI, "GET", Path(ClientAPI, "/servers/%s/users", id), nil, nil, &l)
	return collect(l), err
}

func (c *Client) CreateSubuser(ctx context.Context, id, email string, perms []string) (Subuser, error) {
	var i item[Subuser]
	err := c.JSON(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/users", id), nil,
		map[string]any{"email": email, "permissions": perms}, &i)
	return i.Attributes, err
}

func (c *Client) UpdateSubuser(ctx context.Context, id, uuid string, perms []string) (Subuser, error) {
	var i item[Subuser]
	err := c.JSON(ctx, ClientAPI, "POST", Path(ClientAPI, "/servers/%s/users/%s", id, uuid), nil,
		map[string]any{"permissions": perms}, &i)
	return i.Attributes, err
}

func (c *Client) DeleteSubuser(ctx context.Context, id, uuid string) error {
	_, err := c.Do(ctx, ClientAPI, "DELETE", Path(ClientAPI, "/servers/%s/users/%s", id, uuid), nil, nil)
	return err
}

// --- account ----------------------------------------------------------------

type Account struct {
	ID        int    `json:"id"`
	Admin     bool   `json:"admin"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Language  string `json:"language"`
}

func (c *Client) Account(ctx context.Context) (Account, error) {
	var i item[Account]
	err := c.JSON(ctx, ClientAPI, "GET", "api/client/account", nil, nil, &i)
	return i.Attributes, err
}

type APIKey struct {
	Identifier  string   `json:"identifier"`
	Description string   `json:"description"`
	AllowedIPs  []string `json:"allowed_ips"`
	LastUsedAt  string   `json:"last_used_at"`
	CreatedAt   string   `json:"created_at"`
}

func (c *Client) APIKeys(ctx context.Context) ([]APIKey, error) {
	var l list[APIKey]
	err := c.JSON(ctx, ClientAPI, "GET", "api/client/account/api-keys", nil, nil, &l)
	return collect(l), err
}

func (c *Client) Permissions(ctx context.Context) (map[string]any, error) {
	var v struct {
		Attributes struct {
			Permissions map[string]any `json:"permissions"`
		} `json:"attributes"`
	}
	err := c.JSON(ctx, ClientAPI, "GET", "api/client/permissions", nil, nil, &v)
	return v.Attributes.Permissions, err
}

// --- application API --------------------------------------------------------

func (c *Client) AppServers(ctx context.Context) ([]Server, error) {
	var l list[Server]
	err := c.JSON(ctx, AppAPI, "GET", "api/application/servers", nil, nil, &l)
	return collect(l), err
}

type User struct {
	ID         int    `json:"id"`
	ExternalID string `json:"external_id"`
	UUID       string `json:"uuid"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	FirstName  string `json:"first_name"`
	LastName   string `json:"last_name"`
	Language   string `json:"language"`
	RootAdmin  bool   `json:"root_admin"`
	TwoFactor  bool   `json:"2fa"`
	CreatedAt  string `json:"created_at"`
}

func (c *Client) Users(ctx context.Context) ([]User, error) {
	var l list[User]
	err := c.JSON(ctx, AppAPI, "GET", "api/application/users", nil, nil, &l)
	return collect(l), err
}

type Node struct {
	ID                 int    `json:"id"`
	UUID               string `json:"uuid"`
	Public             bool   `json:"public"`
	Name               string `json:"name"`
	Description        string `json:"description"`
	LocationID         int    `json:"location_id"`
	FQDN               string `json:"fqdn"`
	Scheme             string `json:"scheme"`
	BehindProxy        bool   `json:"behind_proxy"`
	MaintenanceMode    bool   `json:"maintenance_mode"`
	Memory             int    `json:"memory"`
	MemoryOverallocate int    `json:"memory_overallocate"`
	Disk               int    `json:"disk"`
	DiskOverallocate   int    `json:"disk_overallocate"`
	DaemonListen       int    `json:"daemon_listen"`
}

func (c *Client) Nodes(ctx context.Context) ([]Node, error) {
	var l list[Node]
	err := c.JSON(ctx, AppAPI, "GET", "api/application/nodes", nil, nil, &l)
	return collect(l), err
}

type Location struct {
	ID        int    `json:"id"`
	Short     string `json:"short"`
	Long      string `json:"long"`
	CreatedAt string `json:"created_at"`
}

func (c *Client) Locations(ctx context.Context) ([]Location, error) {
	var l list[Location]
	err := c.JSON(ctx, AppAPI, "GET", "api/application/locations", nil, nil, &l)
	return collect(l), err
}

type Nest struct {
	ID          int    `json:"id"`
	UUID        string `json:"uuid"`
	Author      string `json:"author"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (c *Client) Nests(ctx context.Context) ([]Nest, error) {
	var l list[Nest]
	err := c.JSON(ctx, AppAPI, "GET", "api/application/nests", nil, nil, &l)
	return collect(l), err
}

type Egg struct {
	ID          int    `json:"id"`
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	Nest        int    `json:"nest"`
	Author      string `json:"author"`
	Description string `json:"description"`
	DockerImage string `json:"docker_image"`
	Startup     string `json:"startup"`
}

func (c *Client) Eggs(ctx context.Context, nest int) ([]Egg, error) {
	var l list[Egg]
	err := c.JSON(ctx, AppAPI, "GET",
		Path(AppAPI, "/nests/%s/eggs", strconv.Itoa(nest)), nil, nil, &l)
	return collect(l), err
}

// AppServerByIdentifier resolves a short client identifier to the numeric
// server ID the Application API uses.
func (c *Client) AppServerByIdentifier(ctx context.Context, identifier string) (Server, error) {
	servers, err := c.AppServers(ctx)
	if err != nil {
		return Server{}, err
	}
	for _, s := range servers {
		if s.Identifier == identifier || strconv.Itoa(s.ID) == identifier || s.UUID == identifier {
			return s, nil
		}
	}
	return Server{}, fmt.Errorf("no server matching %q on this panel", identifier)
}

type BuildSpec struct {
	Memory, Swap, Disk, IO, CPU     *int
	Threads                         *string
	Databases, Allocations, Backups *int
}

// UpdateBuild changes a server's resource limits. The panel requires the whole
// build object, so current values are read first and only the requested fields
// are replaced.
func (c *Client) UpdateBuild(ctx context.Context, numericID int, cur Server, spec BuildSpec) error {
	pick := func(p *int, d int) int {
		if p != nil {
			return *p
		}
		return d
	}
	body := map[string]any{
		"allocation": nil,
		"memory":     pick(spec.Memory, cur.Limits.Memory),
		"swap":       pick(spec.Swap, cur.Limits.Swap),
		"disk":       pick(spec.Disk, cur.Limits.Disk),
		"io":         pick(spec.IO, cur.Limits.IO),
		"cpu":        pick(spec.CPU, cur.Limits.CPU),
		"feature_limits": map[string]int{
			"databases":   pick(spec.Databases, cur.FeatureLimits.Databases),
			"allocations": pick(spec.Allocations, cur.FeatureLimits.Allocations),
			"backups":     pick(spec.Backups, cur.FeatureLimits.Backups),
		},
	}
	if spec.Threads != nil {
		body["threads"] = *spec.Threads
	} else if cur.Limits.Threads != nil {
		body["threads"] = cur.Limits.Threads
	}
	_, err := c.Do(ctx, AppAPI, "PATCH",
		Path(AppAPI, "/servers/%s/build", strconv.Itoa(numericID)), nil, body)
	return err
}

func (c *Client) Suspend(ctx context.Context, numericID int, suspend bool) error {
	action := "unsuspend"
	if suspend {
		action = "suspend"
	}
	_, err := c.Do(ctx, AppAPI, "POST",
		Path(AppAPI, "/servers/%s/"+action, strconv.Itoa(numericID)), nil, nil)
	return err
}

// secretish matches variable names that conventionally hold a credential.
// Startup variables are free-form, so this is a heuristic on the name rather
// than anything the panel tells us: Pterodactyl has no "secret" flag.
var secretish = []string{
	"PASSWORD", "PASSWD", "SECRET", "TOKEN", "APIKEY", "API_KEY",
	"PRIVATE_KEY", "RCON", "AUTH", "CREDENTIAL", "LICENSE", "LICENCE",
}

// IsSecret reports whether a startup variable's name suggests it holds a
// credential, so its value should not be printed unless explicitly requested.
func IsSecret(envVariable string) bool {
	n := strings.ToUpper(envVariable)
	// A port, a host or a toggle named after a credential is not one itself.
	for _, suffix := range []string{"_PORT", "_HOST", "_ENABLED", "_REQUIRED", "_FILE", "_PATH", "_USER", "_USERNAME"} {
		if strings.HasSuffix(n, suffix) {
			return false
		}
	}
	for _, s := range secretish {
		if strings.Contains(n, s) {
			return true
		}
	}
	return false
}

// Redact replaces a value with a length-preserving placeholder.
func Redact(v string) string {
	if v == "" {
		return ""
	}
	return fmt.Sprintf("<redacted, %d chars>", len(v))
}
