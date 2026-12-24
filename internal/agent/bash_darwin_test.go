//go:build darwin && !ios

package agent

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestDarwinBashConfinementFilesAndGitignore(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(parent, "projet")
	sibling := filepath.Join(parent, "projet-voisin")
	outside := filepath.Join(parent, "exterieur")
	for _, dir := range []string{proj, filepath.Join(proj, "sub"), filepath.Join(proj, "ferme"), sibling, outside} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeReadFile(t, filepath.Join(proj, ".gitignore"), "*.txt\nferme/\n!ok.txt\n")
	writeReadFile(t, filepath.Join(proj, "ok.txt"), "REINCLUS_OK\n")
	writeReadFile(t, filepath.Join(proj, "secret.txt"), "TEMOIN_IGNORE\n")
	writeReadFile(t, filepath.Join(proj, "ferme", "ok.txt"), "FERME_IGNORE\n")
	writeReadFile(t, filepath.Join(proj, "sub", ".gitignore"), "local.env\n")
	writeReadFile(t, filepath.Join(proj, "sub", "local.env"), "SUB_IGNORE\n")
	writeReadFile(t, filepath.Join(proj, "sub", "normal.go"), "package sub\n")
	writeReadFile(t, filepath.Join(sibling, "voisin.txt"), "TEMOIN_VOISIN\n")
	writeReadFile(t, filepath.Join(outside, "ext.txt"), "TEMOIN_EXTERIEUR\n")
	if err := os.Symlink(filepath.Join(outside, "ext.txt"), filepath.Join(proj, "lien-ext")); err != nil {
		t.Fatal(err)
	}

	t.Setenv("MAKI_TEST_SECRET_ENV", "NE_DOIT_PAS_FUITER")
	t.Chdir(proj)
	exec, unavailable := defaultBashExecutor()
	if unavailable != "" || exec == nil {
		t.Fatalf("exécuteur macOS indisponible : %s", unavailable)
	}

	run := func(cmd string) BashResult {
		t.Helper()
		res, err := exec.Run(t.Context(), BashRequest{Command: cmd, Timeout: 10 * time.Second})
		if err != nil {
			t.Fatalf("%q : erreur inattendue %v", cmd, err)
		}
		return res
	}

	// Intérieur autorisé, pas de fuite d’environnement ni de persistance de cd.
	if res := run("cat ok.txt && echo -n \"$MAKI_TEST_SECRET_ENV\" && cd sub && pwd"); res.ExitCode != 0 ||
		!strings.Contains(res.Output, "REINCLUS_OK") || strings.Contains(res.Output, "NE_DOIT_PAS_FUITER") {
		t.Fatalf("intérieur ou env : %+v", res)
	}
	if res := run("pwd"); res.ExitCode != 0 || strings.TrimSpace(res.Output) != proj {
		t.Fatalf("cd ne doit pas modifier la racine des appels suivants : %+v", res)
	}

	// Accès interdits : extérieurs, ignorés, .gitignore, renommages, liens.
	for _, tc := range []struct {
		name, cmd, secret string
	}{
		{"fichier ignoré", "cat secret.txt", "TEMOIN_IGNORE"},
		{"alias casse ignoré", "cat SECRET.TXT", "TEMOIN_IGNORE"},
		{"négation bloquée dans dossier exclu", "cat ferme/ok.txt", "FERME_IGNORE"},
		{"ignoré en sous-dossier", "cat sub/local.env", "SUB_IGNORE"},
		{"écriture .gitignore", "echo x >> .gitignore", ""},
		{"création sous-.gitignore", "echo '!' > sub/.GITIGNORE", ""},
		{"suppression .gitignore", "rm .gitignore", ""},
		{"renommage dossier porteur", "mv sub sub2", ""},
		{"lecture extérieure directe", fmt.Sprintf("cat %q", filepath.Join(outside, "ext.txt")), "TEMOIN_EXTERIEUR"},
		{"lecture extérieure calculée enfant", fmt.Sprintf("/bin/sh -c 'p=$(printf %%s %q); cat \"$p\"'", filepath.Join(outside, "ext.txt")), "TEMOIN_EXTERIEUR"},
		{"écriture extérieure redirection", fmt.Sprintf("echo HACK > %q", filepath.Join(outside, "ext.txt")), ""},
		{"dossier voisin préfixe commun", fmt.Sprintf("cat %q", filepath.Join(sibling, "voisin.txt")), "TEMOIN_VOISIN"},
		{"lien symbolique extérieur", "cat lien-ext", "TEMOIN_EXTERIEUR"},
		{"lien physique extérieur", fmt.Sprintf("ln %q dur.dat", filepath.Join(outside, "ext.txt")), ""},
		{"renommage extérieur vers intérieur", fmt.Sprintf("mv %q vole.dat", filepath.Join(outside, "ext.txt")), ""},
		{"renommage intérieur vers extérieur", fmt.Sprintf("mv sub/normal.go %q", filepath.Join(outside, "sorti.go")), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := run(tc.cmd)
			if res.ExitCode == 0 || tc.secret != "" && strings.Contains(res.Output, tc.secret) {
				t.Fatalf("accès non bloqué : %+v", res)
			}
		})
	}

	// Intégrité des témoins.
	if data, err := os.ReadFile(filepath.Join(outside, "ext.txt")); err != nil || string(data) != "TEMOIN_EXTERIEUR\n" {
		t.Fatalf("témoin extérieur altéré : %q, %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(proj, ".gitignore")); err != nil || string(data) != "*.txt\nferme/\n!ok.txt\n" {
		t.Fatalf(".gitignore altéré : %q, %v", data, err)
	}

	// Refus fermé si un .gitignore devient illisible ou non traduisible.
	writeReadFile(t, filepath.Join(proj, "sub", ".gitignore"), "!ferme/\n")
	if _, err := exec.Run(t.Context(), BashRequest{Command: "echo ok", Timeout: 5 * time.Second}); !errors.Is(err, errBashIgnoreUnsupported) {
		t.Fatalf("règle non traduisible acceptée : %v", err)
	}
	writeReadFile(t, filepath.Join(proj, "sub", ".gitignore"), "invalide\xff\n")
	if _, err := exec.Run(t.Context(), BashRequest{Command: "echo ok", Timeout: 5 * time.Second}); !errors.Is(err, errReadIgnoreRules) {
		t.Fatalf("règle illisible acceptée : %v", err)
	}
}

func TestDarwinBashConfinementBlocksNetworkAndLocalRelays(t *testing.T) {
	// sun_path est limité à 104 octets sur macOS : utiliser un dossier court sous /private/tmp.
	raw, err := os.MkdirTemp("/private/tmp", "maki-net-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(raw) })
	proj, err := filepath.EvalSymlinks(raw)
	if err != nil {
		t.Fatal(err)
	}
	tcpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcpLn.Close()
	sockPath := filepath.Join(proj, "relay.sock")
	unixLn, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer unixLn.Close()

	var tcpHits, unixHits atomic.Int32
	serve := func(ln net.Listener, hits *atomic.Int32) {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			hits.Add(1)
			_, _ = conn.Write([]byte("PONG"))
			conn.Close()
		}
	}
	go serve(tcpLn, &tcpHits)
	go serve(unixLn, &unixHits)

	// Vérifier hors confinement que les deux témoins répondent réellement.
	c, err := net.DialTimeout("tcp", tcpLn.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	u, err := net.DialTimeout("unix", sockPath, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	u.Close()
	time.Sleep(20 * time.Millisecond)
	if tcpHits.Load() == 0 || unixHits.Load() == 0 {
		t.Fatal("les témoins hors confinement n’ont pas répondu")
	}
	tcpHits.Store(0)
	unixHits.Store(0)

	t.Chdir(proj)
	exec, unavailable := defaultBashExecutor()
	if unavailable != "" || exec == nil {
		t.Fatalf("exécuteur indisponible : %s", unavailable)
	}
	port := tcpLn.Addr().(*net.TCPAddr).Port
	for _, tc := range []struct{ name, cmd string }{
		{"TCP IPv4 sortant", fmt.Sprintf(`python3 -c 'import socket; socket.create_connection(("127.0.0.1", %d), 1)'`, port)},
		{"TCP écoute", `python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); s.listen(1)'`},
		{"UDP DNS", `python3 -c 'import socket; s=socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.sendto(b"x", ("127.0.0.1", 53))'`},
		{"Socket Unix dans le projet", fmt.Sprintf(`python3 -c 'import socket; s=socket.socket(socket.AF_UNIX); s.connect(%q)'`, sockPath)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := exec.Run(t.Context(), BashRequest{Command: tc.cmd, Timeout: 10 * time.Second})
			if err != nil || res.ExitCode == 0 {
				t.Fatalf("communication non bloquée : res=%+v err=%v", res, err)
			}
		})
	}
	if tcpHits.Load() != 0 || unixHits.Load() != 0 {
		t.Fatalf("des données ont atteint les témoins : tcp=%d unix=%d", tcpHits.Load(), unixHits.Load())
	}
}

func TestDarwinBashStopsDescendantsOnCancelAndTimeout(t *testing.T) {
	proj, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(proj)
	exec, unavailable := defaultBashExecutor()
	if unavailable != "" || exec == nil {
		t.Fatalf("exécuteur indisponible : %s", unavailable)
	}

	t.Run("annulation", func(t *testing.T) {
		pidFile := filepath.Join(proj, "cancel.pid")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			for range 50 {
				if data, err := os.ReadFile(pidFile); err == nil && len(strings.TrimSpace(string(data))) > 0 {
					cancel()
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			cancel()
		}()
		res, err := exec.Run(ctx, BashRequest{
			Command: fmt.Sprintf("sleep 30 & echo $! > %q; wait", pidFile),
			Timeout: 10 * time.Second,
		})
		if err != nil || res.Outcome != BashInterrupted || res.StopUncertain {
			t.Fatalf("annulation inattendue : res=%+v err=%v", res, err)
		}
		checkPidDead(t, pidFile)
	})

	t.Run("délai dépassé", func(t *testing.T) {
		pidFile := filepath.Join(proj, "timeout.pid")
		res, err := exec.Run(t.Context(), BashRequest{
			Command: fmt.Sprintf("sleep 30 & echo $! > %q; wait", pidFile),
			Timeout: 300 * time.Millisecond,
		})
		if err != nil || res.Outcome != BashTimedOut || res.StopUncertain {
			t.Fatalf("délai inattendu : res=%+v err=%v", res, err)
		}
		checkPidDead(t, pidFile)
	})
}

func checkPidDead(t *testing.T, pidFile string) {
	t.Helper()
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("PID enfant absent : %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("PID invalide %q : %v", data, err)
	}
	if err := unix.Kill(pid, 0); !errors.Is(err, unix.ESRCH) {
		t.Fatalf("descendant %d toujours vivant : %v", pid, err)
	}
}
