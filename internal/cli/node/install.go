package nodecli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"barista/internal/cli/comp"
	"barista/internal/cli/doc"
	"barista/internal/download"
	"barista/internal/node"
	"barista/internal/output"
)

func installCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "install <version>",
		Short: "Download Node.js (sha256-verified) from nodejs.org into the managed install dir",
		Long:  "Download a Node.js distribution from nodejs.org and register it in the user-level registry ~/.barista/node.json. Requires network; no workspace needed.",
		Annotations: map[string]string{doc.DetailKey: "Download a Node.js distribution from nodejs.org and register it in the user-level registry\n" +
			"~/.barista/node.json; requires network access, no workspace. Files land in the managed install dir\n" +
			"(default ~/.barista/toolchains/node; change it with: barista node set-install-dir).\n" +
			"The version may be exact (22.14.0) or a prefix (22, v24): prefixes resolve against the live\n" +
			"nodejs.org index to the highest matching release. When the request is widened to a best match, a\n" +
			"TTY asks for confirmation (answering n aborts as skipped, exit 0); non-TTY, --json and --yes never\n" +
			"prompt and install the best match directly. No matching release at all fails with NODE_NOT_FOUND.\n" +
			"The archive is verified against the official SHASUMS256.txt before extraction, and the unpacked\n" +
			"node is probed with \"node --version\"; a mismatch deletes the partial install.\n" +
			"--mirror selects a download source (official, presets cn|tuna|huawei, or an https:// base URL;\n" +
			"config keys download.mirror / node.download.mirror also apply): the asset comes from the mirror\n" +
			"with automatic fallback to nodejs.org, while the version index and checksums always come from\n" +
			"nodejs.org. --attempts tunes download retries.\n" +
			"Idempotency: installing an already-registered version again creates a second copy under an\n" +
			"auto-suffixed name (node-<version>-1); an explicit --name that collides fails with NODE_EXISTS.\n" +
			"Text output prints the download and progress on stderr and \"installed ...\" on stdout; --json\n" +
			"detail keys: version, downloadUrl, requestedVersion (substituted specs), mirror (when set).\n" +
			"Next steps: barista node list, barista node use <name|version> (workspace default)."},
		Example: `  barista node install 22.14.0
  barista node install 22
  barista node install v24
  barista node install 24 --yes --mirror tuna`,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(1)(cmd, args); err != nil {
				return err
			}
			if _, err := node.NormalizeVersion(args[0]); err != nil {
				return fmt.Errorf("invalid version %q (want e.g. 22.14.0)", args[0])
			}
			if n, _ := cmd.Flags().GetInt("attempts"); n < 1 {
				return fmt.Errorf("invalid --attempts %d (want >= 1)", n)
			}
			if cmd.Flags().Changed("mirror") {
				v, _ := cmd.Flags().GetString("mirror")
				if err := download.ValidateMirror(download.DomainNode, v); err != nil {
					return err
				}
			}
			return nil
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
			version := args[0]
			name, _ := cmd.Flags().GetString("name")
			res := output.Result{Action: "install"}
			failRes := func(e *output.ErrInfo) {
				res.Status = output.StatusFailed
				res.Error = e
				failResult(cmd, p, res)
			}
			if name != "" {
				res.Name = name
				if e := customNameError(name); e != nil {
					failRes(e)
					return nil
				}
				if reg.Find(name) != nil {
					failRes(&output.ErrInfo{
						Code:    output.CodeNodeExists,
						Message: fmt.Sprintf("name %q is already registered", name),
					})
					return nil
				}
			}
			jsonOut, _ := cmd.Flags().GetBool("json")
			versions, e := node.Available(cmd.Context())
			if e != nil {
				failRes(e)
				return nil
			}
			match, found := node.MatchAvailable(versions, version)
			if !found {
				failRes(&output.ErrInfo{
					Code:    output.CodeNodeNotFound,
					Message: fmt.Sprintf("no node version matching %q on nodejs.org", version),
					Hint:    "list versions with: barista node available --all",
				})
				return nil
			}
			normalized, _ := node.NormalizeVersion(version)
			requested := ""
			if match.Version != normalized {
				requested = version
				yes, _ := cmd.Flags().GetBool("yes")
				switch {
				case jsonOut || yes || !output.StdinIsTerminal():
					if !jsonOut {
						fmt.Fprintln(os.Stderr, p.Yellow(fmt.Sprintf("node %s is not available; installing best match %s", version, match.Version)))
					}
				default:
					fmt.Fprintf(os.Stderr, "node %s is not available; install best match %s? [Y/n] ", p.Cyan(version), p.Cyan(match.Version))
					line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
					if a := strings.TrimSpace(line); strings.EqualFold(a, "n") || strings.EqualFold(a, "no") {
						fmt.Println(p.Dim("aborted"))
						res.Status = output.StatusSkipped
						res.Detail = map[string]any{"reason": "aborted", "requestedVersion": requested, "version": match.Version}
						finish(cmd, []output.Result{res})
						return nil
					}
				}
			}
			suffix, e := node.PlatformSuffix(runtime.GOOS, runtime.GOARCH)
			if e != nil {
				failRes(e)
				return nil
			}
			showProgress := !jsonOut && output.StderrIsTerminal()
			mirrorBase, mirrorRaw, ok := resolveMirrorBase(cmd)
			if !ok {
				return nil
			}
			downloadURL := node.DownloadURL(node.DistBase, match.Version, suffix)
			fallbackURL := ""
			if mirrorBase != "" {
				fallbackURL = downloadURL
				downloadURL = node.MirrorDownloadURL(downloadURL, mirrorBase)
			}
			if !jsonOut {
				fmt.Fprintln(os.Stderr, "downloading "+downloadURL)
			}
			attempts, _ := cmd.Flags().GetInt("attempts")
			start := time.Now()
			result, e := node.InstallResolved(cmd.Context(), reg, regPath, match, name, downloadURL, fallbackURL, &download.Options{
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
			})
			if showProgress {
				fmt.Fprintln(os.Stderr)
			}
			if e != nil {
				failRes(e)
				return nil
			}
			res.Name = result.Entry.Name
			res.Path = filepath.ToSlash(result.Entry.Path)
			res.Status = output.StatusOK
			res.Detail = map[string]any{
				"version":     result.Entry.Version,
				"managed":     true,
				"downloadUrl": result.DownloadURL,
			}
			if mirrorRaw != "" {
				res.Detail["mirror"] = mirrorRaw
			}
			if requested != "" {
				res.Detail["requestedVersion"] = requested
			}
			if !jsonOut {
				fmt.Printf("installed %s (%s) at %s\n", p.Cyan(result.Entry.Name), result.Entry.Version, filepath.ToSlash(result.Entry.Path))
			}
			finish(cmd, []output.Result{res})
			return nil
		},
	}
	cmd.Flags().String("name", "", "register under this name (default: node-<version>)")
	cmd.Flags().Bool("yes", false, "install the best match without asking when the requested version is not available")
	cmd.Flags().Int("attempts", download.DefaultAttempts, "number of download attempts on transient failures")
	cmd.Flags().String("mirror", "", "download mirror: official, a preset name (cn|tuna|huawei), or an https:// base URL; overrides config")
	_ = cmd.RegisterFlagCompletionFunc("mirror", comp.Fn(comp.MirrorNames))
	return cmd
}
