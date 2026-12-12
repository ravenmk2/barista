package gitrun

import "testing"

func TestIsPermanentGitError(t *testing.T) {
	permanent := []string{
		"error: cannot pull with rebase: You have unstaged changes.",
		"error: cannot pull with rebase: Your index contains uncommitted changes.",
		"fatal: Authentication failed for 'https://git.example.com/r.git/'",
		"git@git.yyide.com: Permission denied (publickey).",
		"fatal: could not read Username for 'https://x': terminal prompts disabled",
		"Host key verification failed.",
		"remote: Repository not found.",
		"ERROR: The project you were looking for could not be found or you don't have permission to view it.",
		"fatal: 'origin' does not appear to be a git repository",
		"The requested URL returned error: 401",
		"The requested URL returned error: 403",
		"The requested URL returned error: 404",
		"CONFLICT (content): Merge conflict in f.txt",
		"Auto-merging f.txt\nAutomatic merge failed; fix conflicts and then commit the result.",
		"error: Pulling is not possible because you have unmerged files.",
		"error: Your local changes to the following files would be overwritten by merge",
		"fatal: Not possible to fast-forward, aborting.",
		"fatal: refusing to merge unrelated histories",
		"There is no tracking information for the current branch.",
		"fatal: couldn't find remote ref main",
		"error: cannot lock ref 'refs/remotes/origin/main': Unable to create 'C:/ws/r/.git/refs/remotes/origin/main.lock': File exists.\n\nAnother git process seems to be running in this repository, or the lock file may be stale",
		"From https://x\n ! a1b2c3d..e4f5g6h  main -> origin/main  (unable to update local ref)",
	}
	for _, msg := range permanent {
		if !isPermanentGitError(msg) {
			t.Errorf("permanent: not matched: %q", msg)
		}
	}
	transientOrUnknown := []string{
		"fatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists.",
		"ssh: connect to host git.yyide.com port 22: Connection timed out",
		"ssh: connect to host git.yyide.com port 22: Software caused connection abort",
		"kex_exchange_identification: Connection closed by remote host",
		"Connection closed by 10.0.0.1 port 22",
		"fatal: the remote end hung up unexpectedly",
		"fatal: early EOF",
		"error: RPC failed; curl 56 OpenSSL SSL_read: Connection reset by peer",
		"fatal: unable to access 'https://x/': Could not resolve host: x",
		"The requested URL returned error: 429",
		"The requested URL returned error: 502",
		"fatal: unable to access 'https://x/': schannel: SEC_E_UNTRUSTED_ROOT (0x80090325)",
	}
	for _, msg := range transientOrUnknown {
		if isPermanentGitError(msg) {
			t.Errorf("transient/unknown: wrongly matched permanent: %q", msg)
		}
	}
}
