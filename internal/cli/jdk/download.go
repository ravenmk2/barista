package jdkcli

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/download"
	"barista/internal/jdk"
	"barista/internal/output"
	"barista/internal/workspace"
)

func downloadCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "download <distro><major>",
		Short: "Download a JDK archive without installing it",
		Example: `  barista jdk download temurin17
  barista jdk download temurin21 --os linux --arch amd64 --output ~/Downloads`,
		Long: "Download the JDK archive for <distro><major> (e.g. temurin17) without extracting, registering or probing it. Requires network; reads no registry and needs no workspace.",
		Annotations: map[string]string{doc.DetailKey: "Download the JDK archive for <distro><major> (e.g. temurin17) without extracting, registering or probing it. Requires network; reads no registry and needs no workspace.\n" +
			"Cross-platform: --os and --arch select the target (default: current platform); --output is a destination directory or a full file path (default: current directory).\n" +
			"Downloads resume: bytes go to <dest>.part and are renamed on success, so a re-run after an interruption continues where it left off. An existing destination fails with JDK_EXISTS.\n" +
			"The archive is verified against a sha256 when the mirror or the distro provides one; a mismatch fails with JDK_CHECKSUM_MISMATCH and deletes the partial file.\n" +
			"A temurin mirror (--mirror or config download.mirror / jdk.download.mirror) is tried first and falls back to the official source once on failure.\n" +
			"Never prompts. Text output renders progress on stderr and prints \"downloaded <name> (<os>/<arch>) at <path>\" on stdout; --json adds detail keys distro, major, os, arch, url, path, sizeBytes and, when applicable, mirror and sha256."},
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(1)(cmd, args); err != nil {
				return err
			}
			if _, _, ok := jdk.ParseDistroArg(args[0]); !ok {
				return fmt.Errorf("invalid distro %q (want e.g. temurin17)", args[0])
			}
			if o, _ := cmd.Flags().GetString("os"); !validTargetOS(o) {
				return fmt.Errorf("invalid --os %q (want linux, darwin or windows)", o)
			}
			if a, _ := cmd.Flags().GetString("arch"); !validTargetArch(a) {
				return fmt.Errorf("invalid --arch %q (want amd64 or arm64)", a)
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
			distro, major, _ := jdk.ParseDistroArg(args[0])
			prov, ok := jdk.ProviderFor(distro)
			if !ok {
				failResult(cmd, p, output.Result{
					Name:   distro + strconv.Itoa(major),
					Action: "download",
					Status: output.StatusFailed,
					Error: &output.ErrInfo{
						Code:    output.CodeJDKUnsupportedDistro,
						Message: fmt.Sprintf("unsupported distro %q", distro),
						Hint:    "supported: " + strings.Join(jdk.SupportedDistros(), ", ") + "; list releases: barista jdk available",
					},
				})
				return nil
			}
			goos, _ := cmd.Flags().GetString("os")
			goarch, _ := cmd.Flags().GetString("arch")
			outFlag, _ := cmd.Flags().GetString("output")
			runDownload(cmd, p, prov, distro, major, goos, goarch, outFlag)
			return nil
		},
	}
	cmd.Flags().String("os", runtime.GOOS, "target OS (linux|darwin|windows)")
	cmd.Flags().String("arch", runtime.GOARCH, "target architecture (amd64|arm64)")
	cmd.Flags().String("output", "", "destination directory or file path (default: current directory)")
	cmd.Flags().Int("attempts", download.DefaultAttempts, "number of download attempts on transient failures")
	addMirrorFlag(cmd)
	_ = cmd.RegisterFlagCompletionFunc("os", comp.Fn(comp.TargetOSes))
	_ = cmd.RegisterFlagCompletionFunc("arch", comp.Fn(comp.TargetArches))
	_ = cmd.RegisterFlagCompletionFunc("output", comp.Dirs)
	return cmd
}

func runDownload(cmd *cobra.Command, p output.Palette, prov jdk.Provider, distro string, major int, goos, goarch, outFlag string) {
	name := distro + strconv.Itoa(major)
	res := output.Result{Name: name, Action: "download"}
	failRes := func(e *output.ErrInfo) {
		res.Status = output.StatusFailed
		res.Error = e
		failResult(cmd, p, res)
	}
	url, err := prov.ArchiveURL(major, goos, goarch)
	if err != nil {
		failRes(&output.ErrInfo{Code: output.CodeJDKUnsupportedPlatform, Message: err.Error()})
		return
	}
	jsonOut, _ := cmd.Flags().GetBool("json")
	mirrorURL, mirrorSum, mirrorRaw, mirrorWarn, me := resolveTemurinMirror(cmd.Context(), cmd, distro, major, goos, goarch)
	if me != nil {
		fail(cmd, me)
		return
	}
	var fileName string
	if mirrorURL != "" {
		fileName = path.Base(mirrorURL)
	} else {
		var finalURL string
		fileName, finalURL, _ = download.ResolveFileName(cmd.Context(), url)
		if fileName == "" {
			fileName = fallbackFileName(distro, major, goos, goarch, finalURL)
		}
	}
	dest := resolveDestPath(outFlag, fileName)
	if abs, err := filepath.Abs(dest); err == nil {
		dest = abs
	}
	if _, err := os.Stat(dest); err == nil {
		failRes(&output.ErrInfo{
			Code:    output.CodeJDKExists,
			Message: fmt.Sprintf("%s already exists", filepath.ToSlash(dest)),
			Hint:    "delete the file or pass a different --output",
		})
		return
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
	part := dest + ".part"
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
		usedURL, err = download.WithFallback(cmd.Context(), mirrorURL, url, part, dlOpts)
	} else {
		err = download.Download(cmd.Context(), url, part, dlOpts)
	}
	if showProgress {
		fmt.Fprintln(os.Stderr)
	}
	if err != nil {
		failRes(&output.ErrInfo{Code: output.CodeJDKDownloadFailed, Message: err.Error()})
		return
	}
	var sum string
	if mirrorSum != "" {
		sum = mirrorSum
		if !jsonOut {
			fmt.Fprintln(os.Stderr, p.Dim("verifying sha256"))
		}
		if e := jdk.VerifySHA256(part, mirrorSum); e != nil {
			if e.Code == output.CodeJDKChecksumMismatch {
				e.Hint = "the bytes came from a mirror; check your mirror configuration"
			}
			_ = os.Remove(part)
			failRes(e)
			return
		}
	} else if cp, ok := prov.(jdk.ChecksumProvider); ok {
		if s, ok := cp.ExpectedSHA256(major, goos, goarch); ok {
			sum = s
			if !jsonOut {
				fmt.Fprintln(os.Stderr, p.Dim("verifying sha256"))
			}
			if e := jdk.VerifySHA256(part, s); e != nil {
				_ = os.Remove(part)
				failRes(e)
				return
			}
		}
	}
	if err := os.Rename(part, dest); err != nil {
		failRes(&output.ErrInfo{Code: output.CodeJDKDownloadFailed, Message: err.Error()})
		return
	}
	fi, err := os.Stat(dest)
	if err != nil {
		failRes(&output.ErrInfo{Code: output.CodeJDKDownloadFailed, Message: err.Error()})
		return
	}
	res.Status = output.StatusOK
	res.Path = filepath.ToSlash(dest)
	res.Detail = map[string]any{
		"distro":    distro,
		"major":     major,
		"os":        goos,
		"arch":      goarch,
		"url":       usedURL,
		"path":      filepath.ToSlash(dest),
		"sizeBytes": fi.Size(),
	}
	if mirrorRaw != "" {
		res.Detail["mirror"] = mirrorRaw
	}
	if sum != "" {
		res.Detail["sha256"] = sum
	}
	if !jsonOut {
		fmt.Printf("downloaded %s (%s/%s) at %s\n", p.Cyan(name), goos, goarch, filepath.ToSlash(dest))
	}
	finish(cmd, []output.Result{res})
}

func resolveDestPath(outFlag, fileName string) string {
	outFlag = workspace.ExpandHome(outFlag)
	if outFlag == "" {
		return fileName
	}
	if strings.HasSuffix(outFlag, "/") || strings.HasSuffix(outFlag, string(os.PathSeparator)) {
		return filepath.Join(outFlag, fileName)
	}
	if fi, err := os.Stat(outFlag); err == nil && fi.IsDir() {
		return filepath.Join(outFlag, fileName)
	}
	return outFlag
}

func fallbackFileName(distro string, major int, goos, goarch, finalURL string) string {
	jdkSeg := "-jdk"
	if strings.Contains(distro, "jdk") {
		jdkSeg = ""
	}
	return distro + jdkSeg + "-" + strconv.Itoa(major) + "-" + goos + "-" + goarch + archiveExt(finalURL)
}

func archiveExt(rawURL string) string {
	p := rawURL
	if u, err := url.Parse(rawURL); err == nil {
		p = u.Path
	}
	p = strings.ToLower(p)
	switch {
	case strings.HasSuffix(p, ".tar.gz"):
		return ".tar.gz"
	case strings.HasSuffix(p, ".tgz"):
		return ".tgz"
	case strings.HasSuffix(p, ".zip"):
		return ".zip"
	}
	return ""
}

func validTargetOS(s string) bool {
	switch s {
	case "linux", "darwin", "windows":
		return true
	}
	return false
}

func validTargetArch(s string) bool {
	switch s {
	case "amd64", "arm64":
		return true
	}
	return false
}
