package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

const (
	defaultRequest = "/var/lib/sld-network/backup-mount.request.json"
	defaultResult  = "/var/lib/sld-network/backup-mount.result.json"
	defaultMount   = "/mnt/sld-restic"
	defaultRepo    = "/mnt/sld-restic/repo"
	backupUID      = 983
	backupGID      = 983
)

type request struct {
	Protocol          string `json:"protocol"`
	Server            string `json:"server"`
	Share             string `json:"share"`
	Username          string `json:"username,omitempty"`
	Password          string `json:"password,omitempty"`
	Domain            string `json:"domain,omitempty"`
	Security          string `json:"security,omitempty"`
	KerberosPrincipal string `json:"kerberosPrincipal,omitempty"`
	KerberosKeytab    string `json:"kerberosKeytab,omitempty"`
	KerberosPassword  string `json:"kerberosPassword,omitempty"`
	MountPoint        string `json:"mountPoint"`
	RepoPath          string `json:"repoPath"`
}

type result struct {
	OK         bool   `json:"ok"`
	Message    string `json:"message,omitempty"`
	Error      string `json:"error,omitempty"`
	MountPoint string `json:"mountPoint,omitempty"`
	RepoPath   string `json:"repoPath,omitempty"`
}

var (
	serverPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	smbSharePattern = regexp.MustCompile(`^[A-Za-z0-9._$-]+$`)
	userPattern     = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

func main() {
	requestPath := flag.String("request", defaultRequest, "mount request JSON")
	resultPath := flag.String("result", defaultResult, "mount result JSON")
	flag.Parse()
	if err := run(*requestPath, *resultPath); err != nil {
		_ = writeResult(*resultPath, result{OK: false, Error: err.Error()})
		fmt.Fprintln(os.Stderr, "sld-backup-mount:", err)
		os.Exit(1)
	}
}

func run(requestPath, resultPath string) error {
	data, err := os.ReadFile(requestPath)
	if err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	var req request
	if err := json.Unmarshal(data, &req); err != nil {
		return fmt.Errorf("parse request: %w", err)
	}
	if err := validate(&req); err != nil {
		return err
	}
	defer os.Remove(requestPath)

	if req.Protocol != "" {
		if req.Protocol == "nfs" || req.Protocol == "smb" {
			if err := applyMount(req); err != nil {
				return err
			}
		}
	}
	res := result{OK: true, Message: "backup repository mounted", MountPoint: req.MountPoint, RepoPath: req.RepoPath}
	if err := writeResult(resultPath, res); err != nil {
		return err
	}
	fmt.Println(res.Message)
	return nil
}

func validate(req *request) error {
	req.Protocol = strings.ToLower(strings.TrimSpace(req.Protocol))
	req.Server = strings.TrimSpace(req.Server)
	req.Share = strings.TrimSpace(req.Share)
	req.Username = strings.TrimSpace(req.Username)
	req.Domain = strings.TrimSpace(req.Domain)
	req.Security = strings.ToLower(strings.TrimSpace(req.Security))
	req.KerberosPrincipal = strings.TrimSpace(req.KerberosPrincipal)
	req.KerberosKeytab = strings.TrimSpace(req.KerberosKeytab)
	if req.Security == "" {
		if req.Protocol == "smb" {
			req.Security = "ntlmssp"
		} else if req.Protocol == "nfs" {
			req.Security = "sys"
		}
	}
	if req.MountPoint == "" {
		req.MountPoint = defaultMount
	}
	if req.RepoPath == "" {
		req.RepoPath = filepath.Join(req.MountPoint, "repo")
	}
	if req.MountPoint != defaultMount {
		return fmt.Errorf("mount point must be %s", defaultMount)
	}
	if req.RepoPath != defaultRepo {
		return fmt.Errorf("repository path must be %s", defaultRepo)
	}
	if req.Protocol == "" {
		return nil
	}
	if req.KerberosKeytab != "" && !filepath.IsAbs(req.KerberosKeytab) {
		return fmt.Errorf("kerberos keytab must be an absolute path")
	}
	if strings.HasPrefix(req.Security, "krb5") && req.KerberosPrincipal != "" {
		if !strings.Contains(req.KerberosPrincipal, "@") {
			return fmt.Errorf("kerberos principal must include realm")
		}
	}
	if !serverPattern.MatchString(req.Server) {
		return fmt.Errorf("invalid server name")
	}
	switch req.Protocol {
	case "nfs":
		if req.Security != "sys" {
			return fmt.Errorf("nfs security must be sys")
		}
		if !strings.HasPrefix(req.Share, "/") || strings.ContainsAny(req.Share, " \t\r\n,") {
			return fmt.Errorf("invalid NFS export path")
		}
	case "smb":
		switch req.Security {
		case "ntlmssp", "krb5", "krb5i", "krb5p":
		default:
			return fmt.Errorf("invalid SMB security mode")
		}
		if !smbSharePattern.MatchString(req.Share) {
			return fmt.Errorf("invalid SMB share name")
		}
		if req.Security == "ntlmssp" {
			if !userPattern.MatchString(req.Username) {
				return fmt.Errorf("invalid SMB username")
			}
			if strings.ContainsAny(req.Password, "\r\n") || len(req.Password) > 1024 {
				return fmt.Errorf("invalid SMB password")
			}
		}
		if req.Domain != "" && !serverPattern.MatchString(req.Domain) {
			return fmt.Errorf("invalid SMB domain")
		}
	default:
		return fmt.Errorf("unsupported protocol %q", req.Protocol)
	}
	return nil
}

func applyMount(req request) error {
	if _, err := exec.LookPath("mount"); err != nil {
		return fmt.Errorf("mount utility not found")
	}
	ccache, err := ensureKerberos(req)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(defaultMount, 0o755); err != nil {
		return fmt.Errorf("create mount point: %w", err)
	}
	if isMounted(defaultMount) {
		if out, err := exec.Command("umount", defaultMount).CombinedOutput(); err != nil {
			return fmt.Errorf("unmount existing repository: %w: %s", err, strings.TrimSpace(string(out)))
		}
	}

	options := "rw,_netdev,context=system_u:object_r:sld_backup_t:s0"
	source := ""
	fstype := ""
	if req.Protocol == "nfs" {
		source = req.Server + ":" + req.Share
		fstype = "nfs4"
		options += ",hard,timeo=600,retrans=2,sec=" + req.Security
		if strings.HasPrefix(req.Security, "krb5") {
			options += ",noauto"
		}
	} else {
		source = "//" + req.Server + "/" + req.Share
		fstype = "cifs"
		if strings.HasPrefix(req.Security, "krb5") {
			options += ",uid=983,gid=983,file_mode=0600,dir_mode=0700,vers=3.1.1,sec=" + req.Security + ",noauto"
		} else {
			if err := writeSMBCredentials(req); err != nil {
				return err
			}
			options += ",credentials=/etc/sld-network/smb.cred,uid=983,gid=983,file_mode=0600,dir_mode=0700,vers=3.1.1,sec=ntlmssp"
		}
	}
	if err := writeFstab(req, source, fstype, options); err != nil {
		return err
	}
	cmd := exec.Command("mount", defaultMount)
	if ccache != "" {
		cmd.Env = append(os.Environ(), "KRB5CCNAME=FILE:"+ccache)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("mount repository: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if !isMounted(defaultMount) {
		return fmt.Errorf("repository mount did not become active")
	}
	if err := os.MkdirAll(defaultRepo, 0o700); err != nil {
		return fmt.Errorf("create repository directory: %w", err)
	}
	if err := os.Chown(defaultRepo, backupUID, backupGID); err != nil {
		return fmt.Errorf("set repository owner: %w", err)
	}
	if out, err := exec.Command("restorecon", "-RFv", defaultRepo).CombinedOutput(); err != nil {
		return fmt.Errorf("relabel repository: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func ensureKerberos(req request) (string, error) {
	if !strings.HasPrefix(req.Security, "krb5") {
		return "", nil
	}
	if req.KerberosPrincipal == "" {
		// Use the root credential cache if an administrator primed it.
		return "", nil
	}
	if _, err := exec.LookPath("kinit"); err != nil {
		return "", fmt.Errorf("kinit not found; install krb5-workstation")
	}
	if err := os.MkdirAll("/run/sld-backup", 0o700); err != nil {
		return "", err
	}
	// cifs.upcall uses the root default credential cache; KRB5CCNAME on the
	// mount process is not reliably propagated through request-key.
	ccache := "/tmp/krb5cc_0"
	_ = os.Remove(ccache)
	var cmd *exec.Cmd
	if req.KerberosKeytab != "" {
		cmd = exec.Command("kinit", "-k", "-t", req.KerberosKeytab, req.KerberosPrincipal)
	} else {
		if req.KerberosPassword == "" {
			return "", fmt.Errorf("kerberos principal requires keytab or password")
		}
		cmd = exec.Command("kinit", req.KerberosPrincipal)
		cmd.Stdin = strings.NewReader(req.KerberosPassword + "\n")
	}
	cmd.Env = append(os.Environ(), "KRB5CCNAME=FILE:"+ccache)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("obtain Kerberos ticket: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return ccache, nil
}

func isMounted(path string) bool {
	out, err := exec.Command("findmnt", "-n", "-o", "TARGET", "--target", path).CombinedOutput()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == path
}

func writeSMBCredentials(req request) error {
	if err := os.MkdirAll("/etc/sld-network", 0o755); err != nil {
		return fmt.Errorf("create credentials directory: %w", err)
	}
	domain := req.Domain
	if domain == "" {
		domain = "WORKGROUP"
	}
	content := fmt.Sprintf("username=%s\npassword=%s\ndomain=%s\n", req.Username, req.Password, domain)
	if err := os.WriteFile("/etc/sld-network/smb.cred", []byte(content), 0o600); err != nil {
		return fmt.Errorf("write SMB credentials: %w", err)
	}
	return os.Chmod("/etc/sld-network/smb.cred", 0o600)
}

func writeFstab(req request, source, fstype, options string) error {
	const begin = "# BEGIN SLD-NETWORK BACKUP"
	const end = "# END SLD-NETWORK BACKUP"
	current, err := os.ReadFile("/etc/fstab")
	if err != nil {
		return fmt.Errorf("read fstab: %w", err)
	}
	if _, err := os.Stat("/etc/fstab.sld-backup.bak"); os.IsNotExist(err) {
		if err := os.WriteFile("/etc/fstab.sld-backup.bak", current, 0o600); err != nil {
			return fmt.Errorf("backup fstab: %w", err)
		}
	}
	lines := strings.Split(string(current), "\n")
	filtered := make([]string, 0, len(lines)+4)
	skip := false
	for _, line := range lines {
		if strings.TrimSpace(line) == begin {
			skip = true
			continue
		}
		if strings.TrimSpace(line) == end {
			skip = false
			continue
		}
		if !skip {
			filtered = append(filtered, line)
		}
	}
	block := []string{
		begin,
		fmt.Sprintf("%s %s %s %s 0 0", source, req.MountPoint, fstype, options),
		end,
	}
	filtered = append(filtered, block...)
	output := strings.Join(filtered, "\n")
	if !strings.HasSuffix(output, "\n") {
		output += "\n"
	}
	tmp := "/etc/fstab.sld-backup.tmp"
	if err := os.WriteFile(tmp, []byte(output), 0o644); err != nil {
		return fmt.Errorf("write fstab.tmp: %w", err)
	}
	if err := os.Rename(tmp, "/etc/fstab"); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace fstab: %w", err)
	}
	return nil
}

func writeResult(path string, res result) error {
	raw, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if info, err := os.Stat(path); err == nil {
		if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Uid == 0 {
			_ = os.Chown(path, backupUID, backupGID)
		}
	}
	return nil
}
