package jdkcli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"barista/internal/cli/doc"
	"barista/internal/configfile"
	"barista/internal/download"
	"barista/internal/jdk"
	"barista/internal/output"
)

func installCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "install <distro><major>",
		Short: "Download and install a JDK into the managed install dir",
		Example: `  barista jdk install temurin17
  barista jdk install temurin8`,
		Long: "Download and install a JDK into the managed install dir (default ~/.barista/toolchains/jdk). Requires network; no workspace needed.",
		Annotations: map[string]string{doc.DetailKey: "Download, extract and register a JDK under the managed install dir (default ~/.barista/toolchains/jdk; change it with \"jdk set-install-dir\"). Requires network; no workspace needed.\n" +
			"The archive is downloaded with resume and retry, verified against a sha256 when available, extracted to <installDir>/<distro><major>, then probed: a probe failure or a reported major different from the requested one deletes the half-installed directory.\n" +
			"The result is registered with managed:true, so it resolves by major (e.g. barista jdk which 17) and can be deleted from disk with \"jdk uninstall\".\n" +
			"Idempotency: if <distro><major> is already registered the command fails with JDK_EXISTS (reinstall via: barista jdk uninstall <name>); an existing unregistered directory at the target also fails and can be registered with \"jdk add\".\n" +
			"Never prompts. Text output renders progress on stderr and prints \"installed <name> (<distro> <version>) at <path>\" on stdout; --json adds detail keys major, version, distro, managed:true, downloadUrl and, when a mirror was used, mirror."},
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(1)(cmd, args); err != nil {
				return err
			}
			if _, _, ok := jdk.ParseDistroArg(args[0]); !ok {
				return fmt.Errorf("invalid distro %q (want e.g. temurin17)", args[0])
			}
			if n, _ := cmd.Flags().GetInt("attempts"); n < 1 {
				return fmt.Errorf("invalid --attempts %d (want >= 1)", n)
			}
			return validateMirrorFlag(cmd)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			*exitCode = 0
			_, p, ok := userSettings(cmd)
			if !ok {
				return nil
			}
			reg, regPath, ok := loadRegistry(cmd)
			if !ok {
				return nil
			}
			distro, major, _ := jdk.ParseDistroArg(args[0])
			name := distro + strconv.Itoa(major)
			res := output.Result{Name: name, Action: "install"}
			failRes := func(e *output.ErrInfo) {
				res.Status = output.StatusFailed
				res.Error = e
				failResult(cmd, p, res)
			}
			prov, ok := jdk.ProviderFor(distro)
			if !ok {
				failRes(&output.ErrInfo{
					Code:    output.CodeJDKUnsupportedDistro,
					Message: fmt.Sprintf("unsupported distro %q", distro),
					Hint:    "supported: " + strings.Join(jdk.SupportedDistros(), ", ") + "; list releases: barista jdk available",
				})
				return nil
			}
			if reg.Find(name) != nil {
				failRes(&output.ErrInfo{
					Code:    output.CodeJDKExists,
					Message: fmt.Sprintf("JDK %q is already registered", name),
					Hint:    "to reinstall, run: barista jdk uninstall " + name,
				})
				return nil
			}
			root, err := jdk.InstallDir(reg.InstallDir)
			if err != nil {
				fail(cmd, &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()})
				return nil
			}
			url, err := prov.ArchiveURL(major, runtime.GOOS, runtime.GOARCH)
			if err != nil {
				failRes(&output.ErrInfo{Code: output.CodeJDKUnsupportedPlatform, Message: err.Error()})
				return nil
			}
			destDir := filepath.Join(root, name)
			if _, err := os.Stat(destDir); err == nil {
				failRes(&output.ErrInfo{
					Code:    output.CodeJDKExists,
					Message: fmt.Sprintf("%s already exists but is not registered", filepath.ToSlash(destDir)),
					Hint:    fmt.Sprintf("delete it or register it with: barista jdk add %s %s", name, filepath.ToSlash(destDir)),
				})
				return nil
			}
			jsonOut, _ := cmd.Flags().GetBool("json")
			mirrorURL, mirrorSum, mirrorRaw, mirrorWarn, me := resolveTemurinMirror(cmd.Context(), cmd, distro, major, runtime.GOOS, runtime.GOARCH)
			if me != nil {
				fail(cmd, me)
				return nil
			}
			primaryURL := url
			if mirrorURL != "" {
				primaryURL = mirrorURL
			}
			if !jsonOut {
				if mirrorWarn != "" {
					fmt.Fprintln(os.Stderr, p.Yellow(mirrorWarn))
				}
				fmt.Fprintln(os.Stderr, "downloading "+primaryURL)
			}
			tmp, err := os.CreateTemp("", "barista-jdk-*")
			if err != nil {
				failRes(&output.ErrInfo{Code: output.CodeJDKInstallFailed, Message: err.Error()})
				return nil
			}
			tmpPath := tmp.Name()
			_ = tmp.Close()
			defer func() { _ = os.Remove(tmpPath) }()
			showProgress := !jsonOut && output.StderrIsTerminal()
			attempts, _ := cmd.Flags().GetInt("attempts")
			start := time.Now()
			dlOpts := &download.Options{
				Attempts: attempts,
				OnProgress: func(received, total int64) {
					if showProgress {
						fmt.Fprint(os.Stderr, "\r"+output.ProgressLine(p, received, total, time.Since(start)))
					}
				},
				OnRetry: func(attempt int, err error) {
					if showProgress {
						fmt.Fprintln(os.Stderr)
					}
					fmt.Fprintln(os.Stderr, p.Yellow(fmt.Sprintf("download failed: %v; retrying (attempt %d/%d)", err, attempt, attempts)))
				},
				OnFallback: func(fallbackURL string, err error) {
					if showProgress {
						fmt.Fprintln(os.Stderr)
					}
					if !jsonOut {
						fmt.Fprintln(os.Stderr, p.Yellow("mirror unavailable, falling back to "+fallbackURL))
					}
					start = time.Now()
				},
			}
			usedURL := url
			if mirrorURL != "" {
				usedURL, err = download.WithFallback(cmd.Context(), mirrorURL, url, tmpPath, dlOpts)
			} else {
				err = download.Download(cmd.Context(), url, tmpPath, dlOpts)
			}
			if showProgress {
				fmt.Fprintln(os.Stderr)
			}
			if err != nil {
				failRes(&output.ErrInfo{Code: output.CodeJDKDownloadFailed, Message: err.Error()})
				return nil
			}
			if mirrorSum != "" {
				if !jsonOut {
					fmt.Fprintln(os.Stderr, p.Dim("verifying sha256"))
				}
				if e := jdk.VerifySHA256(tmpPath, mirrorSum); e != nil {
					if e.Code == output.CodeJDKChecksumMismatch {
						e.Hint = "the bytes came from a mirror; check your mirror configuration"
					}
					failRes(e)
					return nil
				}
			} else if cp, ok := prov.(jdk.ChecksumProvider); ok {
				if sum, ok := cp.ExpectedSHA256(major, runtime.GOOS, runtime.GOARCH); ok {
					if !jsonOut {
						fmt.Fprintln(os.Stderr, p.Dim("verifying sha256"))
					}
					if e := jdk.VerifySHA256(tmpPath, sum); e != nil {
						failRes(e)
						return nil
					}
				}
			}
			if !jsonOut {
				fmt.Fprintln(os.Stderr, p.Dim("extracting to "+filepath.ToSlash(destDir)))
			}
			if err := os.MkdirAll(root, 0o755); err != nil {
				failRes(&output.ErrInfo{Code: output.CodeJDKInstallFailed, Message: err.Error()})
				return nil
			}
			tmpDest, err := os.MkdirTemp(root, ".tmp-"+name+"-*")
			if err != nil {
				failRes(&output.ErrInfo{Code: output.CodeJDKInstallFailed, Message: err.Error()})
				return nil
			}
			if err := download.Extract(tmpPath, tmpDest); err != nil {
				_ = os.RemoveAll(tmpDest)
				failRes(&output.ErrInfo{Code: output.CodeJDKInstallFailed, Message: err.Error()})
				return nil
			}
			unlock, err := configfile.Lock(regPath)
			if err != nil {
				_ = os.RemoveAll(tmpDest)
				fail(cmd, &output.ErrInfo{Code: output.CodeConfigError, Message: err.Error()})
				return nil
			}
			defer unlock()
			latest, _, ok := loadRegistry(cmd)
			if !ok {
				_ = os.RemoveAll(tmpDest)
				return nil
			}
			if latest.InstallDir != reg.InstallDir || latest.Find(name) != nil {
				_ = os.RemoveAll(tmpDest)
				fail(cmd, &output.ErrInfo{Code: output.CodeConfigError, Message: "installation target changed during download; retry the command"})
				return nil
			}
			reg = latest
			if err := os.Rename(tmpDest, destDir); err != nil {
				_ = os.RemoveAll(tmpDest)
				failRes(&output.ErrInfo{Code: output.CodeJDKInstallFailed, Message: err.Error()})
				return nil
			}
			info, e := jdk.Probe(destDir)
			if e == nil && info.Major != major {
				e = &output.ErrInfo{
					Code:    output.CodeJDKProbeFailed,
					Message: fmt.Sprintf("downloaded JDK reports major %d, want %d", info.Major, major),
				}
			}
			if e != nil {
				_ = os.RemoveAll(destDir)
				failRes(e)
				return nil
			}
			if e := reg.Add(jdk.Entry{Name: name, Major: info.Major, Version: info.Version, Path: info.Home, Managed: true}); e != nil {
				_ = os.RemoveAll(destDir)
				failRes(e)
				return nil
			}
			if !saveRegistry(cmd, reg, regPath) {
				return nil
			}
			res.Status = output.StatusOK
			res.Path = filepath.ToSlash(info.Home)
			res.Detail = map[string]any{
				"major":       info.Major,
				"version":     info.Version,
				"distro":      info.Distro,
				"managed":     true,
				"downloadUrl": usedURL,
			}
			if mirrorRaw != "" {
				res.Detail["mirror"] = mirrorRaw
			}
			if !jsonOut {
				fmt.Printf("installed %s (%s %s) at %s\n", p.Cyan(name), info.Distro, info.Version, filepath.ToSlash(info.Home))
			}
			finish(cmd, []output.Result{res})
			return nil
		},
	}
	cmd.Flags().Int("attempts", download.DefaultAttempts, "number of download attempts on transient failures")
	addMirrorFlag(cmd)
	return cmd
}
